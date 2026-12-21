package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"kubbsv2/internal/model"
)

type CommunityStats struct {
	TodayPosts  int64 `json:"today_posts"`
	OnlineUsers int64 `json:"online_users"`
	TotalPosts  int64 `json:"total_posts"`
	TotalUsers  int64 `json:"total_users"`
}

// RecordView 基于 IP 在配置的去重时间窗口内去重，并将主题浏览增量暂存至 Redis Hash 缓冲。
func (s *ForumService) RecordView(ctx context.Context, threadID uint64, ip string) {
	if s.rdb == nil {
		return
	}
	dedup := s.viewDedupWindow
	if dedup <= 0 {
		dedup = DefaultViewDedupWindow
	}
	uvKey := fmt.Sprintf("kubbs:uv:t:%d:%s", threadID, ip)
	ok, err := s.rdb.SetNX(ctx, uvKey, 1, dedup).Result()
	if err == nil && ok {
		_ = s.rdb.HIncrBy(ctx, "kubbs:views:buffer", strconv.FormatUint(threadID, 10), 1).Err()
	}
}

// FlushViewsToDB 将 Redis 缓冲中的主题浏览量增量批量回写到数据库并扣减已落库计数。
func (s *ForumService) FlushViewsToDB(ctx context.Context) {
	all, err := s.rdb.HGetAll(ctx, "kubbs:views:buffer").Result()
	if err != nil || len(all) == 0 {
		return
	}
	for tidStr, valStr := range all {
		tid, err1 := strconv.ParseUint(tidStr, 10, 64)
		delta, err2 := strconv.ParseInt(valStr, 10, 64)
		if err1 != nil || err2 != nil || delta <= 0 {
			continue
		}
		if err := s.db.WithContext(ctx).Model(&model.Thread{}).
			Where("id = ?", tid).
			UpdateColumn("views_count", gorm.Expr("views_count + ?", delta)).Error; err == nil {
			_ = s.rdb.HIncrBy(ctx, "kubbs:views:buffer", tidStr, -delta).Err()
		}
	}
}

// onlineWin 返回生效的在线活跃判定窗口时长。
func (s *ForumService) onlineWin() time.Duration {
	if s.onlineWindow > 0 {
		return s.onlineWindow
	}
	return DefaultOnlineWindow
}

// CleanupOnlineUsers 从 Redis 在线用户有序集合中清理超过在线窗口未活跃的记录。
func (s *ForumService) CleanupOnlineUsers(ctx context.Context) {
	if s.rdb == nil {
		return
	}
	cutoff := fmt.Sprintf("%d", time.Now().Add(-s.onlineWin()).Unix())
	_ = s.rdb.ZRemRangeByScore(ctx, "kubbs:online:users", "-inf", cutoff).Err()
}

// GetCommunityStats 获取社区今日发帖数、总帖数、总用户数及在线人数统计，优先读取 Redis 缓存。
func (s *ForumService) GetCommunityStats(ctx context.Context) CommunityStats {
	var stats CommunityStats
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, "kubbs:cache:stats").Bytes(); err == nil {
			if json.Unmarshal(raw, &stats) == nil {
				return stats
			}
		}
	}

	todayStart := startOfLocalDay(time.Now())
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).Where("deleted_at IS NULL AND created_at >= ?", todayStart).Count(&stats.TodayPosts).Error
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).Where("deleted_at IS NULL").Count(&stats.TotalPosts).Error
	_ = s.db.WithContext(ctx).Model(&model.User{}).Count(&stats.TotalUsers).Error

	if s.rdb != nil {
		cutoff := fmt.Sprintf("%d", time.Now().Add(-s.onlineWin()).Unix())
		stats.OnlineUsers, _ = s.rdb.ZCount(ctx, "kubbs:online:users", cutoff, "+inf").Result()
	}
	if stats.OnlineUsers < 1 {
		stats.OnlineUsers = 1
	}

	if s.rdb != nil {
		if data, err := json.Marshal(stats); err == nil {
			_ = s.rdb.Set(ctx, "kubbs:cache:stats", data, StatsCacheTTL).Err()
		}
	}
	return stats
}

type HotTag struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// hotTagsCacheKey 热门标签列表 Redis 缓存键名。
const hotTagsCacheKey = "kubbs:cache:hot_tags"

// GetHotTags 统计近期主题中出现频次最高的热门标签列表，优先读取并回填 Redis 缓存。
func (s *ForumService) GetHotTags(ctx context.Context, limit int) []HotTag {
	if limit <= 0 {
		limit = 12
	}
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, hotTagsCacheKey).Bytes(); err == nil {
			var cached []HotTag
			if json.Unmarshal(raw, &cached) == nil {
				if len(cached) > limit {
					return cached[:limit]
				}
				return cached
			}
		}
	}

	var rows []json.RawMessage
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).
		Joins("JOIN boards ON boards.id = threads.board_id AND boards.is_hidden = 0").
		Where("threads.deleted_at IS NULL AND threads.tags_json IS NOT NULL").
		Order("threads.id DESC").
		Limit(1000).
		Pluck("threads.tags_json", &rows).Error

	counts := make(map[string]int)
	for _, raw := range rows {
		var tags []string
		if json.Unmarshal(raw, &tags) != nil {
			continue
		}
		for _, tg := range tags {
			tg = strings.TrimSpace(tg)
			if tg != "" {
				counts[tg]++
			}
		}
	}

	list := make([]HotTag, 0, len(counts))
	for name, cnt := range counts {
		list = append(list, HotTag{Name: name, Count: cnt})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Count != list[j].Count {
			return list[i].Count > list[j].Count
		}
		return list[i].Name < list[j].Name
	})

	if len(list) > limit {
		list = list[:limit]
	}
	if s.rdb != nil {
		if data, err := json.Marshal(list); err == nil {
			_ = s.rdb.Set(ctx, hotTagsCacheKey, data, HotTagsCacheTTL).Err()
		}
	}
	return list
}

// GetHotThreads 按回复数与浏览量倒序查询热门主题列表（忽略大文本列并带 Redis 短缓存）。
func (s *ForumService) GetHotThreads(ctx context.Context, limit int) []model.Thread {
	if limit <= 0 {
		limit = 5
	}
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, hotThreadsCacheKey).Bytes(); err == nil {
			var cached []model.Thread
			if json.Unmarshal(raw, &cached) == nil {
				if len(cached) > limit {
					return cached[:limit]
				}
				return cached
			}
		}
	}
	fetchLimit := limit
	if fetchLimit < 10 {
		fetchLimit = 10
	}
	var list []model.Thread
	_ = s.db.WithContext(ctx).
		Select("threads.id, threads.board_id, threads.user_id, threads.title, threads.replies_count, threads.views_count, threads.created_at").
		Joins("JOIN boards ON boards.id = threads.board_id AND boards.is_hidden = 0").
		Where("threads.deleted_at IS NULL").
		Order("threads.replies_count DESC, threads.views_count DESC").
		Limit(fetchLimit).
		Find(&list).Error
	if s.rdb != nil {
		if data, err := json.Marshal(list); err == nil {
			_ = s.rdb.Set(ctx, hotThreadsCacheKey, data, HotThreadsCacheTTL).Err()
		}
	}
	if len(list) > limit {
		return list[:limit]
	}
	return list
}
