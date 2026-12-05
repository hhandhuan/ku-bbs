package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"kubbsv2/internal/model"
)

type EngagementService struct {
	db      *gorm.DB
	rdb     *redis.Client
	coinSvc *CoinService
	siteSvc *SiteService
}

// NewEngagementService 创建并返回社区成就、活跃度与排行榜服务实例。
func NewEngagementService(db *gorm.DB, rdb *redis.Client, coinSvc *CoinService, siteSvc *SiteService) *EngagementService {
	return &EngagementService{
		db:      db,
		rdb:     rdb,
		coinSvc: coinSvc,
		siteSvc: siteSvc,
	}
}

// ---------- 1. Automatic Achievements & Honor Wall ----------

type AchievementView struct {
	model.Achievement
	Unlocked   bool       `json:"unlocked"`
	UnlockedAt *time.Time `json:"unlocked_at,omitempty"`
	Equipped   bool       `json:"equipped"`
}

// SyncAndListAchievements 按后台配置的动态成就规则惰性评估并幂等解锁新成就，发送通知并返回完整列表。
func (s *EngagementService) SyncAndListAchievements(ctx context.Context, user *model.User) []AchievementView {
	if user == nil || s.db == nil {
		return nil
	}
	defs := model.ActiveAchievements()
	var existing []model.UserAchievement
	_ = s.db.WithContext(ctx).Where("user_id = ?", user.ID).Find(&existing).Error
	owned := make(map[string]time.Time, len(existing))
	for _, item := range existing {
		owned[item.Code] = item.UnlockedAt
	}

	// Only compute stats needed by unowned active achievements
	needMetrics := make(map[string]bool)
	for _, def := range defs {
		if _, ok := owned[def.Code]; !ok && def.Metric != "manual" {
			needMetrics[def.Metric] = true
		}
	}

	var threadsCount, digestCount, bestAnswerCount, totalLikes, followersCount int64
	if needMetrics["threads_count"] {
		_ = s.db.WithContext(ctx).Model(&model.Thread{}).
			Where("user_id = ? AND deleted_at IS NULL", user.ID).Count(&threadsCount).Error
	}
	if needMetrics["digest_count"] {
		_ = s.db.WithContext(ctx).Model(&model.Thread{}).
			Where("user_id = ? AND is_digest = 1 AND deleted_at IS NULL", user.ID).Count(&digestCount).Error
	}
	if needMetrics["best_answers"] {
		_ = s.db.WithContext(ctx).Table("threads t").
			Joins("JOIN replies r ON t.accepted_reply_id = r.id").
			Where("r.user_id = ? AND t.deleted_at IS NULL AND r.deleted_at IS NULL", user.ID).
			Count(&bestAnswerCount).Error
	}
	if needMetrics["total_likes"] {
		var tLikes, rLikes int64
		_ = s.db.WithContext(ctx).Model(&model.Thread{}).
			Where("user_id = ? AND deleted_at IS NULL", user.ID).
			Select("COALESCE(SUM(likes_count), 0)").Scan(&tLikes).Error
		_ = s.db.WithContext(ctx).Model(&model.Reply{}).
			Where("user_id = ? AND deleted_at IS NULL", user.ID).
			Select("COALESCE(SUM(likes_count), 0)").Scan(&rLikes).Error
		totalLikes = tLikes + rLikes
	}
	if needMetrics["followers_count"] {
		_ = s.db.WithContext(ctx).Model(&model.UserFollow{}).
			Where("followee_id = ?", user.ID).Count(&followersCount).Error
	}
	var streak int
	if needMetrics["checkin_streak"] && s.coinSvc != nil {
		_, _, streak = s.coinSvc.CheckinStatus(ctx, user.ID)
	}

	var toUnlock []model.Achievement
	for _, def := range defs {
		if _, ok := owned[def.Code]; ok {
			continue
		}
		met := false
		switch def.Metric {
		case "user_id_lte":
			met = user.ID <= uint64(def.Threshold)
		case "threads_count":
			met = threadsCount >= int64(def.Threshold)
		case "digest_count":
			met = digestCount >= int64(def.Threshold)
		case "best_answers":
			met = bestAnswerCount >= int64(def.Threshold)
		case "total_likes":
			met = totalLikes >= int64(def.Threshold)
		case "checkin_streak":
			met = streak >= int(def.Threshold)
		case "reputation":
			met = user.Reputation >= def.Threshold
		case "followers_count":
			met = followersCount >= int64(def.Threshold)
		}
		if met {
			toUnlock = append(toUnlock, def)
		}
	}

	if len(toUnlock) > 0 {
		now := time.Now()
		for _, def := range toUnlock {
			rec := model.UserAchievement{
				UserID:     user.ID,
				Code:       def.Code,
				UnlockedAt: now,
			}
			res := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&rec)
			if res.Error == nil && res.RowsAffected > 0 {
				owned[def.Code] = now
				_ = s.db.WithContext(ctx).Create(&model.Notification{
					UserID:    user.ID,
					Type:      "system",
					Title:     fmt.Sprintf("恭喜解锁社区成就「%s」！", def.Name),
					Content:   fmt.Sprintf("达成条件：%s。可前往个人主页成就墙佩戴展示该荣誉成就。", def.Description),
					Link:      "/profile",
					IsRead:    false,
					CreatedAt: now,
				}).Error
				invalidateUnreadCache(ctx, s.rdb, user.ID)
			}
		}
	}

	out := make([]AchievementView, 0, len(defs))
	for _, def := range defs {
		v := AchievementView{
			Achievement: def,
			Equipped:    user.EquippedAchievement == def.Code,
		}
		if ts, ok := owned[def.Code]; ok {
			t := ts
			v.Unlocked = true
			v.UnlockedAt = &t
		}
		out = append(out, v)
	}
	return out
}

// EquipAchievement 校验解锁状态后设置或取消用户个人主页展示的荣誉成就。
func (s *EngagementService) EquipAchievement(ctx context.Context, userID uint64, code string) error {
	code = strings.TrimSpace(code)
	if code != "" {
		if model.FindAchievement(code) == nil {
			return fmt.Errorf("%w: 未知成就编码", ErrInvalidInput)
		}
		var cnt int64
		_ = s.db.WithContext(ctx).Model(&model.UserAchievement{}).
			Where("user_id = ? AND code = ?", userID, code).Count(&cnt).Error
		if cnt == 0 {
			return fmt.Errorf("%w: 你尚未解锁该成就", ErrForbidden)
		}
	}
	return s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
		"equipped_achievement": code,
		"updated_at":           time.Now(),
	}).Error
}

// ---------- 2. Pinned Featured Thread on Profile ----------

// PinProfileThread 设置或取消用户在个人主页置顶展示的精选主题。
func (s *EngagementService) PinProfileThread(ctx context.Context, userID uint64, threadID *uint64) error {
	var val any = nil
	if threadID != nil && *threadID > 0 {
		var t model.Thread
		if err := s.db.WithContext(ctx).
			Where("id = ? AND user_id = ? AND deleted_at IS NULL", *threadID, userID).
			First(&t).Error; err != nil {
			return fmt.Errorf("%w: 只能置顶自己发表的有效主题", ErrNotFound)
		}
		val = t.ID
	}
	return s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
		"pinned_thread_id": val,
		"updated_at":       time.Now(),
	}).Error
}

// GetPinnedThread 查询指定 ID 的有效置顶主题及其所属版块信息。
func (s *EngagementService) GetPinnedThread(ctx context.Context, threadID *uint64) *model.Thread {
	if threadID == nil || *threadID == 0 || s.db == nil {
		return nil
	}
	var t model.Thread
	if err := s.db.WithContext(ctx).Preload("Board").
		Where("id = ? AND deleted_at IS NULL", *threadID).First(&t).Error; err != nil {
		return nil
	}
	return &t
}

// ---------- 3. Activity Heatmap (Past 26 Weeks / 182 Days) ----------

type HeatmapCell struct {
	Date  string
	Count int
	Level int // 0..4
}

type HeatmapData struct {
	Weeks      [][]HeatmapCell
	TotalCount int
	ActiveDays int
}

// GetUserActivityHeatmap 聚合用户近 26 周的发帖、回复与签到记录，生成活跃度热力图数据。
func (s *EngagementService) GetUserActivityHeatmap(ctx context.Context, userID uint64) HeatmapData {
	const numWeeks = model.ProfileHeatmapWeeks
	today := time.Now()
	endDay := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	// Align end of grid to Sunday of current week, start to Monday (numWeeks-1) weeks earlier
	daysSinceMon := (int(endDay.Weekday()) + 6) % 7
	startDay := endDay.AddDate(0, 0, -daysSinceMon-(numWeeks-1)*7)

	counts := make(map[string]int, 64)
	type dayAgg struct {
		Day string
		Cnt int
	}
	if s.db != nil {
		var rows []dayAgg
		_ = s.db.WithContext(ctx).Raw(
			`SELECT DATE_FORMAT(created_at, '%Y-%m-%d') AS day, COUNT(*) AS cnt
			 FROM threads WHERE user_id = ? AND deleted_at IS NULL AND created_at >= ?
			 GROUP BY day`, userID, startDay).Scan(&rows).Error
		for _, r := range rows {
			counts[r.Day] += r.Cnt
		}

		rows = nil
		_ = s.db.WithContext(ctx).Raw(
			`SELECT DATE_FORMAT(created_at, '%Y-%m-%d') AS day, COUNT(*) AS cnt
			 FROM replies WHERE user_id = ? AND deleted_at IS NULL AND created_at >= ?
			 GROUP BY day`, userID, startDay).Scan(&rows).Error
		for _, r := range rows {
			counts[r.Day] += r.Cnt
		}

		rows = nil
		_ = s.db.WithContext(ctx).Raw(
			`SELECT DATE_FORMAT(created_at, '%Y-%m-%d') AS day, COUNT(*) AS cnt
			 FROM coin_logs WHERE user_id = ? AND biz_type IN ('checkin', 'retro_checkin') AND created_at >= ?
			 GROUP BY day`, userID, startDay).Scan(&rows).Error
		for _, r := range rows {
			counts[r.Day] += r.Cnt
		}
	}

	weeks := make([][]HeatmapCell, 0, numWeeks)
	totalCount := 0
	activeDays := 0

	for w := 0; w < numWeeks; w++ {
		week := make([]HeatmapCell, 0, 7)
		for d := 0; d < 7; d++ {
			cur := startDay.AddDate(0, 0, w*7+d)
			if cur.After(endDay) {
				week = append(week, HeatmapCell{Date: "", Count: -1, Level: -1})
				continue
			}
			ds := cur.Format("2006-01-02")
			c := counts[ds]
			totalCount += c
			if c > 0 {
				activeDays++
			}
			lv := 0
			switch {
			case c >= 6:
				lv = 4
			case c >= 4:
				lv = 3
			case c >= 2:
				lv = 2
			case c >= 1:
				lv = 1
			}
			week = append(week, HeatmapCell{Date: ds, Count: c, Level: lv})
		}
		weeks = append(weeks, week)
	}
	return HeatmapData{
		Weeks:      weeks,
		TotalCount: totalCount,
		ActiveDays: activeDays,
	}
}

// ---------- 4. Daily Community Tasks ----------

type DailyTaskItem struct {
	Code        string `json:"code"`
	Title       string `json:"title"`
	Current     int    `json:"current"`
	Target      int    `json:"target"`
	RewardCoins int    `json:"reward_coins"`
	RewardRep   int    `json:"reward_rep"`
	Completed   bool   `json:"completed"`
	Claimed     bool   `json:"claimed"`
}

// GetDailyTasks 统计用户今日签到、点赞和发帖/回复进度，并结合铜币流水返回每日任务状态列表。
func (s *EngagementService) GetDailyTasks(ctx context.Context, userID uint64) []DailyTaskItem {
	if userID == 0 {
		return nil
	}
	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	dayTag := now.Format("2006-01-02")

	checkedIn := 0
	if s.coinSvc != nil {
		if ok, _, _ := s.coinSvc.CheckinStatus(ctx, userID); ok {
			checkedIn = 1
		}
	}

	var tLikes, rLikes, todayThreads, todayReplies int64
	_ = s.db.WithContext(ctx).Model(&model.ThreadLike{}).
		Where("user_id = ? AND created_at >= ?", userID, dayStart).Count(&tLikes).Error
	_ = s.db.WithContext(ctx).Model(&model.ReplyLike{}).
		Where("user_id = ? AND created_at >= ?", userID, dayStart).Count(&rLikes).Error
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).
		Where("user_id = ? AND deleted_at IS NULL AND created_at >= ?", userID, dayStart).Count(&todayThreads).Error
	_ = s.db.WithContext(ctx).Model(&model.Reply{}).
		Where("user_id = ? AND deleted_at IS NULL AND created_at >= ?", userID, dayStart).Count(&todayReplies).Error

	// Check claimed tasks today from coin_logs (authoritative, survives Redis restart)
	var claimedLogs []model.CoinLog
	_ = s.db.WithContext(ctx).Select("reason").
		Where("user_id = ? AND biz_type = 'daily_task' AND created_at >= ?", userID, dayStart).
		Find(&claimedLogs).Error
	claimedMap := make(map[string]bool, len(claimedLogs))
	for _, cl := range claimedLogs {
		for _, spec := range defaultDailyTaskSpecs {
			if strings.Contains(cl.Reason, "["+dayTag+":"+spec.Code+"]") {
				claimedMap[spec.Code] = true
			}
		}
	}

	progressByCode := map[string]int{
		"checkin":    checkedIn,
		"like_2":     int(tLikes + rLikes),
		"interact_1": int(todayThreads + todayReplies),
	}

	items := make([]DailyTaskItem, 0, len(defaultDailyTaskSpecs))
	for _, spec := range defaultDailyTaskSpecs {
		cur := progressByCode[spec.Code]
		if cur > spec.Target {
			cur = spec.Target
		}
		items = append(items, DailyTaskItem{
			Code:        spec.Code,
			Title:       spec.Title,
			Current:     cur,
			Target:      spec.Target,
			RewardCoins: spec.RewardCoins,
			RewardRep:   spec.RewardRep,
			Completed:   cur >= spec.Target,
			Claimed:     claimedMap[spec.Code],
		})
	}
	return items
}

// ClaimDailyTask 校验每日任务完成与领取状态后，在事务中幂等发放铜币与威望奖励。
func (s *EngagementService) ClaimDailyTask(ctx context.Context, userID uint64, code string) (coins int, rep int, balance uint, err error) {
	tasks := s.GetDailyTasks(ctx, userID)
	var target *DailyTaskItem
	for i := range tasks {
		if tasks[i].Code == code {
			target = &tasks[i]
			break
		}
	}
	if target == nil {
		return 0, 0, 0, fmt.Errorf("%w: 无效的每日任务", ErrInvalidInput)
	}
	if !target.Completed {
		return 0, 0, 0, fmt.Errorf("%w: 任务尚未完成，请先去完成目标", ErrInvalidInput)
	}
	if target.Claimed {
		return 0, 0, 0, fmt.Errorf("%w: 今日已领取该任务奖励", ErrConflict)
	}

	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	marker := fmt.Sprintf("[%s:%s]", now.Format("2006-01-02"), target.Code)
	reason := fmt.Sprintf("每日任务「%s」奖励 %s", target.Title, marker)

	dailyCap := DefaultDailyRepCap
	if s.siteSvc != nil {
		dailyCap = s.siteSvc.GetConfig(ctx).DailyRepCap
	}

	var leveledUp bool
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var dup int64
		_ = tx.Model(&model.CoinLog{}).
			Where("user_id = ? AND biz_type = 'daily_task' AND created_at >= ? AND reason LIKE ?", userID, dayStart, "%"+marker+"%").
			Count(&dup).Error
		if dup > 0 {
			return fmt.Errorf("%w: 今日已领取该任务奖励", ErrConflict)
		}
		var txErr error
		balance, txErr = adjustCoinsTx(tx, userID, target.RewardCoins, "daily_task", nil, reason, now)
		if txErr != nil {
			return txErr
		}
		leveledUp, txErr = grantReputationTx(ctx, tx, s.rdb, userID, target.RewardRep, dailyCap, now)
		return txErr
	})
	if err != nil {
		return 0, 0, 0, err
	}
	if leveledUp {
		invalidateUnreadCache(ctx, s.rdb, userID)
	}
	return target.RewardCoins, target.RewardRep, balance, nil
}

// ---------- 5. Community Leaderboard & Weekly Top 3 Crown ----------

type LeaderboardEntry struct {
	Rank       int
	User       model.User
	Metric     int64
	MetricName string
}

const weeklyTop3CacheKey = "kubbs:leaderboard:weekly_top3"

// GetWeeklyTopRanks 获取本周活跃榜前三名用户排名映射，优先读取 10 分钟 TTL 的 Redis 缓存。
func (s *EngagementService) GetWeeklyTopRanks(ctx context.Context) map[uint64]int {
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, weeklyTop3CacheKey).Bytes(); err == nil {
			var cached map[uint64]int
			if json.Unmarshal(raw, &cached) == nil {
				return cached
			}
		}
	}
	entries := s.GetLeaderboard(ctx, "weekly", 3)
	ranks := make(map[uint64]int, len(entries))
	for _, e := range entries {
		ranks[e.User.ID] = e.Rank
	}
	if s.rdb != nil {
		if data, err := json.Marshal(ranks); err == nil {
			_ = s.rdb.Set(ctx, weeklyTop3CacheKey, data, WeeklyTop3CacheTTL).Err()
		}
	}
	return ranks
}

type leaderScoreRow struct {
	UserID uint64
	Score  int64
}

// GetLeaderboard 按指定榜单类型（本周活跃、最佳答案或社区威望）查询社区排行榜数据。
func (s *EngagementService) GetLeaderboard(ctx context.Context, tab string, limit int) []LeaderboardEntry {
	if limit <= 0 || limit > model.MaxListPageSize {
		limit = model.LeaderboardDefaultLimit
	}
	switch tab {
	case "weekly":
		since := time.Now().AddDate(0, 0, -7)
		var rows []leaderScoreRow
		_ = s.db.WithContext(ctx).Raw(`
			SELECT user_id, SUM(pts) AS score FROM (
				SELECT user_id, COUNT(*) * 3 AS pts FROM threads WHERE deleted_at IS NULL AND created_at >= ? GROUP BY user_id
				UNION ALL
				SELECT user_id, COUNT(*) AS pts FROM replies WHERE deleted_at IS NULL AND created_at >= ? GROUP BY user_id
			) agg
			GROUP BY user_id
			ORDER BY score DESC
			LIMIT ?`, since, since, limit).Scan(&rows).Error
		return s.hydrateLeaderboard(ctx, rows, "本周活跃度")

	case "answers":
		var rows []leaderScoreRow
		_ = s.db.WithContext(ctx).Raw(`
			SELECT r.user_id AS user_id, COUNT(*) AS score
			FROM threads t
			JOIN replies r ON t.accepted_reply_id = r.id
			WHERE t.deleted_at IS NULL AND r.deleted_at IS NULL
			GROUP BY r.user_id
			ORDER BY score DESC
			LIMIT ?`, limit).Scan(&rows).Error
		return s.hydrateLeaderboard(ctx, rows, "最佳答案")

	default:
		var users []model.User
		_ = s.db.WithContext(ctx).
			Where("status = 1").
			Order("reputation DESC, id ASC").
			Limit(limit).Find(&users).Error
		out := make([]LeaderboardEntry, 0, len(users))
		for i, u := range users {
			out = append(out, LeaderboardEntry{
				Rank:       i + 1,
				User:       u,
				Metric:     int64(u.Reputation),
				MetricName: "社区威望",
			})
		}
		return out
	}
}

// hydrateLeaderboard 根据聚合得分行批量加载正常状态用户信息并组装带排名的榜单条目。
func (s *EngagementService) hydrateLeaderboard(ctx context.Context, rows []leaderScoreRow, metricName string) []LeaderboardEntry {
	if len(rows) == 0 {
		return nil
	}
	ids := make([]uint64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.UserID)
	}
	var users []model.User
	_ = s.db.WithContext(ctx).Where("id IN ? AND status = 1", ids).Find(&users).Error
	userMap := make(map[uint64]model.User, len(users))
	for _, u := range users {
		userMap[u.ID] = u
	}
	out := make([]LeaderboardEntry, 0, len(rows))
	rank := 1
	for _, r := range rows {
		u, ok := userMap[r.UserID]
		if !ok {
			continue
		}
		out = append(out, LeaderboardEntry{
			Rank:       rank,
			User:       u,
			Metric:     r.Score,
			MetricName: metricName,
		})
		rank++
	}
	return out
}
