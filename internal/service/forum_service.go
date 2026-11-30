package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"kubbsv2/internal/model"
)

type ForumService struct {
	db      *gorm.DB
	rdb     *redis.Client
	md      *MarkdownRenderer
	siteSvc *SiteService
}

type ThreadListFilter struct {
	Category        string
	BoardID         uint64
	Tag             string
	FollowingUserID uint64
	Digest          bool
	Hot             bool
	Keyword         string
	SortBy          string
	Page            int
	PageSize        int
}

type CommunityStats struct {
	TodayPosts  int64 `json:"today_posts"`
	OnlineUsers int64 `json:"online_users"`
	TotalPosts  int64 `json:"total_posts"`
	TotalUsers  int64 `json:"total_users"`
}

type PollInput struct {
	Title      string   `json:"title"`
	IsMultiple bool     `json:"is_multiple"`
	ExpireDays int      `json:"expire_days"`
	Options    []string `json:"options"`
}

// NewForumService 创建论坛核心业务服务实例，整合数据库、Redis、Markdown 渲染与站点配置服务。
func NewForumService(db *gorm.DB, rdb *redis.Client, md *MarkdownRenderer, siteSvc *SiteService) *ForumService {
	return &ForumService{db: db, rdb: rdb, md: md, siteSvc: siteSvc}
}

// RenderPreviewHTML 将发帖或回复的 Markdown 原文渲染为安全过滤后的预览 HTML。
func (s *ForumService) RenderPreviewHTML(contentMD string) string {
	return s.md.RenderSafeHTML(contentMD)
}

// ListHomeCategories 按排序权重查询已启用且在首页展示的版块分类列表。
func (s *ForumService) ListHomeCategories(ctx context.Context) []model.BoardCategory {
	var cats []model.BoardCategory
	_ = s.db.WithContext(ctx).
		Where("is_active = 1 AND show_on_home = 1").
		Order("sort_order ASC, id ASC").
		Find(&cats).Error
	return cats
}

// ListActiveCategories 按排序权重查询所有已启用的版块分类列表。
func (s *ForumService) ListActiveCategories(ctx context.Context) []model.BoardCategory {
	var cats []model.BoardCategory
	_ = s.db.WithContext(ctx).
		Where("is_active = 1").
		Order("sort_order ASC, id ASC").
		Find(&cats).Error
	return cats
}

// ListBoards 查询所有可见版块，并补全各版块今日发帖数及指定用户的关注状态。
func (s *ForumService) ListBoards(ctx context.Context, userID uint64) ([]model.Board, error) {
	var boards []model.Board
	if err := s.db.WithContext(ctx).Where("is_hidden = 0").Order("sort_order ASC, id ASC").Find(&boards).Error; err != nil {
		return nil, err
	}

	// Count today's threads per board
	todayStart := time.Now().Truncate(24 * time.Hour)
	type boardCount struct {
		BoardID uint64
		Cnt     int64
	}
	var counts []boardCount
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).
		Select("board_id, COUNT(*) AS cnt").
		Where("deleted_at IS NULL AND created_at >= ?", todayStart).
		Group("board_id").Scan(&counts).Error
	countMap := make(map[uint64]int64, len(counts))
	for _, c := range counts {
		countMap[c.BoardID] = c.Cnt
	}

	followedMap := make(map[uint64]bool)
	if userID > 0 {
		var follows []model.BoardFollow
		_ = s.db.WithContext(ctx).Where("user_id = ?", userID).Find(&follows).Error
		for _, f := range follows {
			followedMap[f.BoardID] = true
		}
	}

	for i := range boards {
		boards[i].TodayCount = countMap[boards[i].ID]
		boards[i].Followed = followedMap[boards[i].ID]
	}
	return boards, nil
}

// GetBoardBySlug 按标识 slug 查询单个可见版块，并附带今日发帖数及当前用户关注状态。
func (s *ForumService) GetBoardBySlug(ctx context.Context, slug string, userID uint64) (*model.Board, error) {
	var b model.Board
	err := s.db.WithContext(ctx).Where("slug = ? AND is_hidden = 0", slug).First(&b).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if userID > 0 {
		var cnt int64
		_ = s.db.WithContext(ctx).Model(&model.BoardFollow{}).Where("user_id = ? AND board_id = ?", userID, b.ID).Count(&cnt).Error
		b.Followed = cnt > 0
	}
	todayStart := time.Now().Truncate(24 * time.Hour)
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).
		Where("board_id = ? AND deleted_at IS NULL AND created_at >= ?", b.ID, todayStart).
		Count(&b.TodayCount).Error
	return &b, nil
}

// ToggleFollowBoard 切换用户对指定版块的关注状态，返回切换后的关注结果。
func (s *ForumService) ToggleFollowBoard(ctx context.Context, userID uint64, slug string) (bool, error) {
	b, err := s.GetBoardBySlug(ctx, slug, userID)
	if err != nil {
		return false, err
	}
	if b.Followed {
		err = s.db.WithContext(ctx).Where("user_id = ? AND board_id = ?", userID, b.ID).Delete(&model.BoardFollow{}).Error
		return false, err
	}
	err = s.db.WithContext(ctx).Create(&model.BoardFollow{
		UserID:    userID,
		BoardID:   b.ID,
		CreatedAt: time.Now(),
	}).Error
	return true, err
}

// ListThreads 按筛选条件分页查询主题列表，预加载作者、版块与末回用户并解析标签及投票标记。
func (s *ForumService) ListThreads(ctx context.Context, f ThreadListFilter) ([]model.Thread, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize <= 0 || f.PageSize > 50 {
		f.PageSize = 20
	}

	q := s.db.WithContext(ctx).Model(&model.Thread{}).Where("threads.deleted_at IS NULL")
	if f.BoardID > 0 {
		q = q.Where("threads.board_id = ?", f.BoardID)
	}
	if f.Category != "" && f.Category != "all" {
		q = q.Joins("JOIN boards ON boards.id = threads.board_id").Where("boards.category = ?", f.Category)
	}
	if f.FollowingUserID > 0 {
		q = q.Where(
			"(threads.board_id IN (SELECT board_id FROM board_follows WHERE user_id = ?) OR threads.user_id IN (SELECT followee_id FROM user_follows WHERE follower_id = ?))",
			f.FollowingUserID, f.FollowingUserID,
		)
	}
	if tag := strings.TrimSpace(f.Tag); tag != "" {
		q = q.Where("JSON_CONTAINS(threads.tags_json, JSON_QUOTE(?))", tag)
	}
	if f.Digest {
		q = q.Where("threads.is_digest = 1")
	}
	if f.Hot {
		q = q.Where("threads.replies_count >= 10 OR threads.views_count >= 100")
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Joins("LEFT JOIN users u_search ON u_search.id = threads.user_id").
			Where("threads.title LIKE ? OR threads.content_md LIKE ? OR u_search.username LIKE ?", like, like, like)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	orderClause := "threads.is_pinned DESC, threads.bumped_at DESC"
	switch f.SortBy {
	case "replies":
		orderClause = "threads.replies_count DESC, threads.id DESC"
	case "views":
		orderClause = "threads.views_count DESC, threads.id DESC"
	}

	var threads []model.Thread
	err := q.Preload("Board").
		Preload("Author").
		Preload("Author.EquippedMedal").
		Preload("LastReplyUser").
		Order(orderClause).
		Offset((f.Page - 1) * f.PageSize).
		Limit(f.PageSize).
		Find(&threads).Error
	if err != nil {
		return nil, 0, err
	}
	for i := range threads {
		threads[i].ParseTags()
	}
	s.attachPollFlags(ctx, threads)
	return threads, total, nil
}

// attachPollFlags 批量查询并回填主题列表是否包含投票的标记位。
func (s *ForumService) attachPollFlags(ctx context.Context, threads []model.Thread) {
	if len(threads) == 0 {
		return
	}
	ids := make([]uint64, len(threads))
	for i, t := range threads {
		ids[i] = t.ID
	}
	var pollThreadIDs []uint64
	_ = s.db.WithContext(ctx).Model(&model.Poll{}).
		Where("thread_id IN ?", ids).
		Pluck("thread_id", &pollThreadIDs).Error
	if len(pollThreadIDs) == 0 {
		return
	}
	pollSet := make(map[uint64]bool, len(pollThreadIDs))
	for _, tid := range pollThreadIDs {
		pollSet[tid] = true
	}
	for i := range threads {
		threads[i].HasPoll = pollSet[threads[i].ID]
	}
}

// GetThreadDetail 查询主题详情与分页回复列表，并附带当前浏览者的点赞与收藏状态。
func (s *ForumService) GetThreadDetail(ctx context.Context, threadID uint64, viewerID uint64, sort string, page, pageSize int) (*model.Thread, []model.Reply, int64, int, bool, bool, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	var t model.Thread
	err := s.db.WithContext(ctx).
		Preload("Board").
		Preload("Author").
		Preload("Author.EquippedMedal").
		Where("id = ? AND deleted_at IS NULL", threadID).
		First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, 0, 1, false, false, ErrNotFound
	}
	if err != nil {
		return nil, nil, 0, 1, false, false, err
	}
	t.ParseTags()

	rqBase := s.db.WithContext(ctx).Model(&model.Reply{}).Where("thread_id = ? AND deleted_at IS NULL", threadID)
	if sort == "author" {
		rqBase = rqBase.Where("user_id = ?", t.UserID)
	}
	var totalReplies int64
	_ = rqBase.Count(&totalReplies).Error
	totalPages := int((totalReplies + int64(pageSize) - 1) / int64(pageSize))
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}

	rq := s.db.WithContext(ctx).
		Preload("Author").
		Preload("Author.EquippedMedal").
		Preload("QuoteReply").
		Preload("QuoteReply.Author").
		Where("thread_id = ? AND deleted_at IS NULL", threadID)

	switch sort {
	case "desc":
		rq = rq.Order("floor_num DESC")
	case "author":
		rq = rq.Where("user_id = ?", t.UserID).Order("floor_num ASC")
	default:
		rq = rq.Order("floor_num ASC")
	}

	var replies []model.Reply
	if err := rq.Offset((page - 1) * pageSize).Limit(pageSize).Find(&replies).Error; err != nil {
		return nil, nil, 0, 1, false, false, err
	}

	var liked, bookmarked bool
	if viewerID > 0 {
		var c int64
		_ = s.db.WithContext(ctx).Model(&model.ThreadLike{}).Where("user_id = ? AND thread_id = ?", viewerID, threadID).Count(&c).Error
		liked = c > 0
		_ = s.db.WithContext(ctx).Model(&model.Bookmark{}).Where("user_id = ? AND thread_id = ?", viewerID, threadID).Count(&c).Error
		bookmarked = c > 0

		if len(replies) > 0 {
			replyIDs := make([]uint64, len(replies))
			for i, r := range replies {
				replyIDs[i] = r.ID
			}
			var rLikes []model.ReplyLike
			_ = s.db.WithContext(ctx).Where("user_id = ? AND reply_id IN ?", viewerID, replyIDs).Find(&rLikes).Error
			rLikeMap := make(map[uint64]bool, len(rLikes))
			for _, rl := range rLikes {
				rLikeMap[rl.ReplyID] = true
			}
			for i := range replies {
				replies[i].Liked = rLikeMap[replies[i].ID]
			}
		}
	}
	return &t, replies, totalReplies, totalPages, liked, bookmarked, nil
}

// FindReplyPage 根据当前排序方式与分页大小计算指定楼层所在的页码。
func (s *ForumService) FindReplyPage(ctx context.Context, threadID uint64, floorNum uint, sort string, pageSize int) int {
	if floorNum == 0 || pageSize <= 0 {
		return 1
	}
	q := s.db.WithContext(ctx).Model(&model.Reply{}).Where("thread_id = ? AND deleted_at IS NULL", threadID)
	if sort == "desc" {
		q = q.Where("floor_num > ?", floorNum)
	} else {
		q = q.Where("floor_num < ?", floorNum)
	}
	var before int64
	_ = q.Count(&before).Error
	return int(before/int64(pageSize)) + 1
}

// CreateThread 校验输入与敏感词后在事务内创建主题、托管悬赏、创建投票、发放奖励并通知 @ 提及用户。
func (s *ForumService) CreateThread(ctx context.Context, userID uint64, boardSlug, title, contentMD string, tags []string, pollIn *PollInput, bountyCoins uint) (*model.Thread, error) {
	if bountyCoins != 0 && bountyCoins != 20 && bountyCoins != 50 && bountyCoins != 100 {
		return nil, fmt.Errorf("%w: 悬赏金额仅支持 0 / 20 / 50 / 100 铜币", ErrInvalidInput)
	}
	title = strings.TrimSpace(title)
	contentMD = strings.TrimSpace(contentMD)
	if len([]rune(title)) < 4 || len([]rune(title)) > 60 || len([]rune(contentMD)) < 5 {
		return nil, fmt.Errorf("%w: 标题需 4~60 字，正文不少于 5 字", ErrInvalidInput)
	}
	if s.siteSvc != nil {
		var err error
		if title, err = s.siteSvc.FilterSensitive(ctx, title); err != nil {
			return nil, err
		}
		if contentMD, err = s.siteSvc.FilterSensitive(ctx, contentMD); err != nil {
			return nil, err
		}
	}

	var cleanPollOpts []string
	if pollIn != nil && strings.TrimSpace(pollIn.Title) != "" {
		for _, opt := range pollIn.Options {
			opt = strings.TrimSpace(opt)
			if opt != "" && len(cleanPollOpts) < 6 {
				cleanPollOpts = append(cleanPollOpts, opt)
			}
		}
		if len(cleanPollOpts) < 2 {
			return nil, fmt.Errorf("%w: 投票至少需要 2 个有效选项", ErrInvalidInput)
		}
	}

	var board model.Board
	if err := s.db.WithContext(ctx).Where("slug = ?", boardSlug).First(&board).Error; err != nil {
		return nil, ErrNotFound
	}

	cleanTags := make([]string, 0, 4)
	for _, tg := range tags {
		tg = strings.TrimSpace(tg)
		if tg != "" && len(cleanTags) < 4 {
			cleanTags = append(cleanTags, tg)
		}
	}
	tagsBytes, _ := json.Marshal(cleanTags)

	postCoins := 10
	if s.siteSvc != nil {
		postCoins = s.siteSvc.GetConfig(ctx).PostCoins
	}

	now := time.Now()
	t := model.Thread{
		BoardID:     board.ID,
		UserID:      userID,
		Title:       title,
		ContentMD:   contentMD,
		ContentHTML: s.md.RenderSafeHTML(contentMD),
		TagsJSON:    tagsBytes,
		BountyCoins: bountyCoins,
		BountyPaid:  false,
		BumpedAt:    now,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	var mentionedIDs []uint64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&t).Error; err != nil {
			return err
		}
		if bountyCoins > 0 {
			if _, err := adjustCoinsTx(tx, userID, -int(bountyCoins), "bounty_escrow", &t.ID, fmt.Sprintf("发布悬赏主题《%s》托管铜币", t.Title), now); err != nil {
				return err
			}
		}
		if len(cleanPollOpts) >= 2 {
			var expiresAt *time.Time
			if pollIn.ExpireDays > 0 {
				exp := now.Add(time.Duration(pollIn.ExpireDays) * 24 * time.Hour)
				expiresAt = &exp
			}
			poll := model.Poll{
				ThreadID:   t.ID,
				Title:      strings.TrimSpace(pollIn.Title),
				IsMultiple: pollIn.IsMultiple,
				ExpiresAt:  expiresAt,
				CreatedAt:  now,
			}
			if err := tx.Create(&poll).Error; err != nil {
				return err
			}
			for i, label := range cleanPollOpts {
				opt := model.PollOption{
					PollID:    poll.ID,
					Label:     label,
					SortOrder: i + 1,
					CreatedAt: now,
				}
				if err := tx.Create(&opt).Error; err != nil {
					return err
				}
			}
		}
		if err := tx.Model(&model.Board{}).Where("id = ?", board.ID).Updates(map[string]any{
			"topics_count": gorm.Expr("topics_count + 1"),
			"updated_at":   now,
		}).Error; err != nil {
			return err
		}
		if postCoins > 0 {
			if _, err := adjustCoinsTx(tx, userID, postCoins, "post", &t.ID, "发表新主题奖励", now); err != nil {
				return err
			}
		}
		if up, _ := grantReputationTx(ctx, tx, s.rdb, userID, 3, true, now); up {
			mentionedIDs = append(mentionedIDs, userID)
		}

		mentionedIDs = append(mentionedIDs, notifyMentionsTx(tx, userID, nil, contentMD, fmt.Sprintf("在主题《%s》中提到了你", t.Title), fmt.Sprintf("/t/%d", t.ID), now)...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, uid := range mentionedIDs {
		invalidateUnreadCache(ctx, s.rdb, uid)
	}
	_ = s.rdb.Del(ctx, "kubbs:cache:stats", hotTagsCacheKey).Err()
	return &t, nil
}

// GetThreadPoll 查询主题关联的投票详情、各选项得票占比及指定用户的投票状态。
func (s *ForumService) GetThreadPoll(ctx context.Context, threadID, viewerID uint64) *model.Poll {
	var poll model.Poll
	err := s.db.WithContext(ctx).
		Preload("Options", func(db *gorm.DB) *gorm.DB {
			return db.Order("sort_order ASC, id ASC")
		}).
		Where("thread_id = ?", threadID).
		First(&poll).Error
	if err != nil {
		return nil
	}

	if poll.ExpiresAt != nil && time.Now().After(*poll.ExpiresAt) {
		poll.IsExpired = true
	}

	var totalVotes uint
	for _, opt := range poll.Options {
		totalVotes += opt.VotesCount
	}
	poll.TotalVotes = totalVotes

	selectedMap := make(map[uint64]bool)
	if viewerID > 0 {
		var votes []model.PollVote
		_ = s.db.WithContext(ctx).Where("poll_id = ? AND user_id = ?", poll.ID, viewerID).Find(&votes).Error
		if len(votes) > 0 {
			poll.UserVoted = true
			for _, v := range votes {
				selectedMap[v.OptionID] = true
			}
		}
	}

	for i := range poll.Options {
		poll.Options[i].Selected = selectedMap[poll.Options[i].ID]
		if totalVotes > 0 {
			poll.Options[i].Percent = int(poll.Options[i].VotesCount * 100 / totalVotes)
		}
	}
	return &poll
}

// VotePoll 在事务内校验投票截止时间、单多选规则及防重限制后提交投票并累加票数。
func (s *ForumService) VotePoll(ctx context.Context, userID, pollID uint64, optionIDs []uint64) (*model.Poll, error) {
	if len(optionIDs) == 0 {
		return nil, fmt.Errorf("%w: 请至少选择一个投票选项", ErrInvalidInput)
	}

	// Deduplicate option IDs
	uniqueIDs := make([]uint64, 0, len(optionIDs))
	seen := make(map[uint64]bool, len(optionIDs))
	for _, id := range optionIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			uniqueIDs = append(uniqueIDs, id)
		}
	}

	now := time.Now()
	var threadID uint64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var poll model.Poll
		if err := tx.First(&poll, pollID).Error; err != nil {
			return ErrNotFound
		}
		threadID = poll.ThreadID

		if poll.ExpiresAt != nil && now.After(*poll.ExpiresAt) {
			return fmt.Errorf("%w: 该投票已截止", ErrForbidden)
		}
		if !poll.IsMultiple && len(uniqueIDs) > 1 {
			return fmt.Errorf("%w: 该投票仅限单选", ErrInvalidInput)
		}

		var already int64
		if err := tx.Model(&model.PollVote{}).Where("poll_id = ? AND user_id = ?", pollID, userID).Count(&already).Error; err != nil {
			return err
		}
		if already > 0 {
			return fmt.Errorf("%w: 你已经参与过该投票", ErrConflict)
		}

		var validCount int64
		if err := tx.Model(&model.PollOption{}).Where("poll_id = ? AND id IN ?", pollID, uniqueIDs).Count(&validCount).Error; err != nil {
			return err
		}
		if int(validCount) != len(uniqueIDs) {
			return fmt.Errorf("%w: 包含无效的投票选项", ErrInvalidInput)
		}

		for _, optID := range uniqueIDs {
			if err := tx.Create(&model.PollVote{
				PollID:    pollID,
				OptionID:  optID,
				UserID:    userID,
				CreatedAt: now,
			}).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.PollOption{}).Where("id = ?", optID).
				UpdateColumn("votes_count", gorm.Expr("votes_count + 1")).Error; err != nil {
				return err
			}
		}

		return tx.Model(&model.Poll{}).Where("id = ?", pollID).
			UpdateColumn("total_voters", gorm.Expr("total_voters + 1")).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetThreadPoll(ctx, threadID, userID), nil
}

// UpdateThread 校验作者权限与敏感词后在事务内更新主题内容及版块归属，并同步版块主题计数与热标签缓存。
func (s *ForumService) UpdateThread(ctx context.Context, userID uint64, threadID uint64, boardSlug, title, contentMD string, tags []string) (*model.Thread, error) {
	title = strings.TrimSpace(title)
	contentMD = strings.TrimSpace(contentMD)
	if s.siteSvc != nil {
		var err error
		if title, err = s.siteSvc.FilterSensitive(ctx, title); err != nil {
			return nil, err
		}
		if contentMD, err = s.siteSvc.FilterSensitive(ctx, contentMD); err != nil {
			return nil, err
		}
	}
	var t model.Thread
	if err := s.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", threadID).First(&t).Error; err != nil {
		return nil, ErrNotFound
	}
	if t.UserID != userID {
		return nil, ErrForbidden
	}

	var board model.Board
	if err := s.db.WithContext(ctx).Where("slug = ?", boardSlug).First(&board).Error; err != nil {
		return nil, ErrNotFound
	}

	tagsBytes, _ := json.Marshal(tags)
	now := time.Now()
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Thread{}).Where("id = ?", threadID).Updates(map[string]any{
			"board_id":     board.ID,
			"title":        title,
			"content_md":   contentMD,
			"content_html": s.md.RenderSafeHTML(contentMD),
			"tags_json":    tagsBytes,
			"updated_at":   now,
		}).Error; err != nil {
			return err
		}
		if t.BoardID != board.ID {
			_ = tx.Model(&model.Board{}).Where("id = ? AND topics_count > 0", t.BoardID).Updates(map[string]any{
				"topics_count": gorm.Expr("topics_count - 1"),
				"updated_at":   now,
			}).Error
			_ = tx.Model(&model.Board{}).Where("id = ?", board.ID).Updates(map[string]any{
				"topics_count": gorm.Expr("topics_count + 1"),
				"updated_at":   now,
			}).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = s.rdb.Del(ctx, hotTagsCacheKey).Err()
	return &t, nil
}

// CreateReply 校验输入与锁定状态后在事务内发表回复、更新主题活跃信息、发放奖励并通知相关用户。
func (s *ForumService) CreateReply(ctx context.Context, userID uint64, threadID uint64, quoteReplyID *uint64, contentMD string) (*model.Reply, error) {
	contentMD = strings.TrimSpace(contentMD)
	if len([]rune(contentMD)) < 2 {
		return nil, fmt.Errorf("%w: 回复内容不能少于 2 个字", ErrInvalidInput)
	}
	if s.siteSvc != nil {
		var err error
		if contentMD, err = s.siteSvc.FilterSensitive(ctx, contentMD); err != nil {
			return nil, err
		}
	}

	replyCoins := 2
	if s.siteSvc != nil {
		replyCoins = s.siteSvc.GetConfig(ctx).ReplyCoins
	}

	now := time.Now()
	var reply model.Reply
	var threadTitle string
	var threadAuthorID uint64
	var quotedUserID uint64
	var mentionedIDs []uint64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var t model.Thread
		if err := tx.Where("id = ? AND deleted_at IS NULL", threadID).First(&t).Error; err != nil {
			return ErrNotFound
		}
		if t.IsLocked {
			return fmt.Errorf("%w: 该主题已锁定，禁止回复", ErrForbidden)
		}
		threadTitle = t.Title
		threadAuthorID = t.UserID

		if quoteReplyID != nil && *quoteReplyID > 0 {
			var qReply model.Reply
			if err := tx.Where("id = ? AND thread_id = ? AND deleted_at IS NULL", *quoteReplyID, threadID).First(&qReply).Error; err == nil {
				quotedUserID = qReply.UserID
			} else {
				quoteReplyID = nil
			}
		}

		var maxFloor uint
		_ = tx.Model(&model.Reply{}).Where("thread_id = ?", threadID).
			Select("COALESCE(MAX(floor_num), 1)").Scan(&maxFloor).Error

		reply = model.Reply{
			ThreadID:     threadID,
			UserID:       userID,
			FloorNum:     maxFloor + 1,
			QuoteReplyID: quoteReplyID,
			ContentMD:    contentMD,
			ContentHTML:  s.md.RenderSafeHTML(contentMD),
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if err := tx.Create(&reply).Error; err != nil {
			return err
		}

		if err := tx.Model(&model.Thread{}).Where("id = ?", threadID).Updates(map[string]any{
			"replies_count":      gorm.Expr("replies_count + 1"),
			"last_reply_user_id": userID,
			"last_reply_at":      now,
			"bumped_at":          now,
			"updated_at":         now,
		}).Error; err != nil {
			return err
		}

		if replyCoins > 0 {
			if _, err := adjustCoinsTx(tx, userID, replyCoins, "reply", &reply.ID, "参与回复奖励", now); err != nil {
				return err
			}
		}
		if up, _ := grantReputationTx(ctx, tx, s.rdb, userID, 1, true, now); up {
			mentionedIDs = append(mentionedIDs, userID)
		}

		var actor model.User
		_ = tx.Select("username").First(&actor, userID).Error
		link := fmt.Sprintf("/t/%d?floor=%d#floor-%d", threadID, reply.FloorNum, reply.FloorNum)

		excluded := map[uint64]bool{userID: true}
		if threadAuthorID != userID {
			excluded[threadAuthorID] = true
			_ = tx.Create(&model.Notification{
				UserID:    threadAuthorID,
				ActorID:   &userID,
				Type:      "reply",
				Title:     fmt.Sprintf("%s 回复了你的主题《%s》", actor.Username, threadTitle),
				Link:      link,
				IsRead:    false,
				CreatedAt: now,
			}).Error
		}
		if quotedUserID > 0 && quotedUserID != userID && quotedUserID != threadAuthorID {
			excluded[quotedUserID] = true
			_ = tx.Create(&model.Notification{
				UserID:    quotedUserID,
				ActorID:   &userID,
				Type:      "quote",
				Title:     fmt.Sprintf("%s 在《%s》中引用回复了你", actor.Username, threadTitle),
				Link:      link,
				IsRead:    false,
				CreatedAt: now,
			}).Error
		}
		mentionedIDs = notifyMentionsTx(tx, userID, excluded, contentMD, fmt.Sprintf("在《%s》的回复中提到了你", threadTitle), link, now)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if threadAuthorID != userID {
		invalidateUnreadCache(ctx, s.rdb, threadAuthorID)
	}
	if quotedUserID > 0 && quotedUserID != userID && quotedUserID != threadAuthorID {
		invalidateUnreadCache(ctx, s.rdb, quotedUserID)
	}
	for _, uid := range mentionedIDs {
		invalidateUnreadCache(ctx, s.rdb, uid)
	}
	return &reply, nil
}

// notifyMentionsTx 在事务内提取 Markdown 中的 @ 提及用户并写入提及通知，跳过发送者与排除名单。
func notifyMentionsTx(tx *gorm.DB, actorID uint64, excluded map[uint64]bool, contentMD, suffix, link string, now time.Time) []uint64 {
	names := ExtractMentions(contentMD)
	if len(names) == 0 {
		return nil
	}
	var actor model.User
	_ = tx.Select("username").First(&actor, actorID).Error

	var targets []model.User
	_ = tx.Select("id, username").Where("username IN ?", names).Find(&targets).Error
	notified := make([]uint64, 0, len(targets))
	for _, u := range targets {
		if u.ID == actorID || (excluded != nil && excluded[u.ID]) {
			continue
		}
		_ = tx.Create(&model.Notification{
			UserID:    u.ID,
			ActorID:   &actorID,
			Type:      "mention",
			Title:     fmt.Sprintf("%s %s", actor.Username, suffix),
			Link:      link,
			IsRead:    false,
			CreatedAt: now,
		}).Error
		notified = append(notified, u.ID)
	}
	return notified
}

// ToggleLikeThread 在事务内切换用户对主题的点赞状态，同步更新点赞数与作者威望值。
func (s *ForumService) ToggleLikeThread(ctx context.Context, userID, threadID uint64) (bool, uint, error) {
	now := time.Now()
	var liked bool
	var count uint

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing model.ThreadLike
		err := tx.Where("user_id = ? AND thread_id = ?", userID, threadID).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := tx.Create(&model.ThreadLike{UserID: userID, ThreadID: threadID, CreatedAt: now}).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.Thread{}).Where("id = ?", threadID).Updates(map[string]any{
				"likes_count": gorm.Expr("likes_count + 1"),
				"updated_at":  now,
			}).Error; err != nil {
				return err
			}
			liked = true
		} else if err == nil {
			if err := tx.Delete(&existing).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.Thread{}).Where("id = ? AND likes_count > 0", threadID).Updates(map[string]any{
				"likes_count": gorm.Expr("likes_count - 1"),
				"updated_at":  now,
			}).Error; err != nil {
				return err
			}
			liked = false
		} else {
			return err
		}
		var t model.Thread
		_ = tx.Select("likes_count, user_id").First(&t, threadID).Error
		count = t.LikesCount
		if t.UserID > 0 && t.UserID != userID {
			if liked {
				if up, _ := grantReputationTx(ctx, tx, s.rdb, t.UserID, 2, true, now); up {
					invalidateUnreadCache(ctx, s.rdb, t.UserID)
				}
			} else {
				_ = tx.Model(&model.User{}).Where("id = ? AND reputation >= 2", t.UserID).UpdateColumn("reputation", gorm.Expr("reputation - 2")).Error
			}
		}
		return nil
	})
	return liked, count, err
}

// ToggleLikeReply 在事务内切换用户对回复的点赞状态，同步更新点赞数与回复作者威望值。
func (s *ForumService) ToggleLikeReply(ctx context.Context, userID, replyID uint64) (bool, uint, error) {
	now := time.Now()
	var liked bool
	var count uint

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing model.ReplyLike
		err := tx.Where("user_id = ? AND reply_id = ?", userID, replyID).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := tx.Create(&model.ReplyLike{UserID: userID, ReplyID: replyID, CreatedAt: now}).Error; err != nil {
				return err
			}
			_ = tx.Model(&model.Reply{}).Where("id = ?", replyID).Updates(map[string]any{
				"likes_count": gorm.Expr("likes_count + 1"),
				"updated_at":  now,
			}).Error
			liked = true
		} else if err == nil {
			_ = tx.Delete(&existing).Error
			_ = tx.Model(&model.Reply{}).Where("id = ? AND likes_count > 0", replyID).Updates(map[string]any{
				"likes_count": gorm.Expr("likes_count - 1"),
				"updated_at":  now,
			}).Error
			liked = false
		} else {
			return err
		}
		var r model.Reply
		_ = tx.Select("likes_count, user_id").First(&r, replyID).Error
		count = r.LikesCount
		if r.UserID > 0 && r.UserID != userID {
			if liked {
				if up, _ := grantReputationTx(ctx, tx, s.rdb, r.UserID, 2, true, now); up {
					invalidateUnreadCache(ctx, s.rdb, r.UserID)
				}
			} else {
				_ = tx.Model(&model.User{}).Where("id = ? AND reputation >= 2", r.UserID).UpdateColumn("reputation", gorm.Expr("reputation - 2")).Error
			}
		}
		return nil
	})
	return liked, count, err
}

// ToggleBookmark 切换用户对指定主题的收藏状态，返回切换后的收藏结果。
func (s *ForumService) ToggleBookmark(ctx context.Context, userID, threadID uint64) (bool, error) {
	var existing model.Bookmark
	err := s.db.WithContext(ctx).Where("user_id = ? AND thread_id = ?", userID, threadID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return true, s.db.WithContext(ctx).Create(&model.Bookmark{
			UserID:    userID,
			ThreadID:  threadID,
			CreatedAt: time.Now(),
		}).Error
	}
	if err != nil {
		return false, err
	}
	return false, s.db.WithContext(ctx).Delete(&existing).Error
}

// RecordView 基于 IP 在 Redis 中做 30 分钟浏览去重，并将主题浏览增量暂存至 Redis Hash 缓冲。
func (s *ForumService) RecordView(ctx context.Context, threadID uint64, ip string) {
	uvKey := fmt.Sprintf("kubbs:uv:t:%d:%s", threadID, ip)
	ok, err := s.rdb.SetNX(ctx, uvKey, 1, 30*time.Minute).Result()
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

// CleanupOnlineUsers 从 Redis 在线用户有序集合中清理超过 15 分钟未活跃的记录。
func (s *ForumService) CleanupOnlineUsers(ctx context.Context) {
	cutoff := fmt.Sprintf("%d", time.Now().Add(-15*time.Minute).Unix())
	_ = s.rdb.ZRemRangeByScore(ctx, "kubbs:online:users", "-inf", cutoff).Err()
}

// ExpirePinnedThreads 批量取消已到达置顶截止时间的主题置顶状态。
func (s *ForumService) ExpirePinnedThreads(ctx context.Context) {
	now := time.Now()
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).
		Where("is_pinned = 1 AND pinned_until IS NOT NULL AND pinned_until <= ?", now).
		Updates(map[string]any{
			"is_pinned":    false,
			"pinned_until": nil,
			"updated_at":   now,
		}).Error
}

// GetCommunityStats 获取社区今日发帖数、总帖数、总用户数及在线人数统计，优先读取 Redis 缓存。
func (s *ForumService) GetCommunityStats(ctx context.Context) CommunityStats {
	var stats CommunityStats
	if raw, err := s.rdb.Get(ctx, "kubbs:cache:stats").Bytes(); err == nil {
		if json.Unmarshal(raw, &stats) == nil {
			return stats
		}
	}

	todayStart := time.Now().Truncate(24 * time.Hour)
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).Where("deleted_at IS NULL AND created_at >= ?", todayStart).Count(&stats.TodayPosts).Error
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).Where("deleted_at IS NULL").Count(&stats.TotalPosts).Error
	_ = s.db.WithContext(ctx).Model(&model.User{}).Count(&stats.TotalUsers).Error

	cutoff := fmt.Sprintf("%d", time.Now().Add(-15*time.Minute).Unix())
	stats.OnlineUsers, _ = s.rdb.ZCount(ctx, "kubbs:online:users", cutoff, "+inf").Result()
	if stats.OnlineUsers < 1 {
		stats.OnlineUsers = 1
	}

	if data, err := json.Marshal(stats); err == nil {
		_ = s.rdb.Set(ctx, "kubbs:cache:stats", data, 3*time.Minute).Err()
	}
	return stats
}

type HotTag struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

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
		Where("deleted_at IS NULL AND tags_json IS NOT NULL").
		Order("id DESC").
		Limit(1000).
		Pluck("tags_json", &rows).Error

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
			_ = s.rdb.Set(ctx, hotTagsCacheKey, data, 5*time.Minute).Err()
		}
	}
	return list
}

// GetHotThreads 按回复数与浏览量倒序查询热门主题列表。
func (s *ForumService) GetHotThreads(ctx context.Context, limit int) []model.Thread {
	var list []model.Thread
	_ = s.db.WithContext(ctx).Where("deleted_at IS NULL").
		Order("replies_count DESC, views_count DESC").Limit(limit).Find(&list).Error
	return list
}

// GetAcceptedReply 根据被采纳回复 ID 查询最佳答案详情并预加载作者及佩戴勋章。
func (s *ForumService) GetAcceptedReply(ctx context.Context, replyID *uint64) *model.Reply {
	if replyID == nil || *replyID == 0 {
		return nil
	}
	var r model.Reply
	if err := s.db.WithContext(ctx).
		Preload("Author").
		Preload("Author.EquippedMedal").
		Where("id = ? AND deleted_at IS NULL", *replyID).
		First(&r).Error; err != nil {
		return nil
	}
	return &r
}

// DeleteOwnThread 校验作者身份后在事务内软删除主题、退还未结算悬赏铜币并扣减版块主题计数。
func (s *ForumService) DeleteOwnThread(ctx context.Context, userID, threadID uint64) (string, error) {
	now := time.Now()
	var boardSlug string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var t model.Thread
		if err := tx.Preload("Board").Where("id = ? AND deleted_at IS NULL", threadID).First(&t).Error; err != nil {
			return ErrNotFound
		}
		if t.UserID != userID {
			return ErrForbidden
		}
		boardSlug = t.Board.Slug
		if err := tx.Model(&model.Thread{}).Where("id = ?", t.ID).Updates(map[string]any{
			"deleted_at": now,
			"bounty_paid": true,
			"updated_at": now,
		}).Error; err != nil {
			return err
		}
		if t.BountyCoins > 0 && !t.BountyPaid {
			if _, err := adjustCoinsTx(tx, t.UserID, int(t.BountyCoins), "bounty_refund", &t.ID, fmt.Sprintf("删除未结悬赏主题《%s》退还铜币", t.Title), now); err != nil {
				return err
			}
		}
		return tx.Model(&model.Board{}).Where("id = ? AND topics_count > 0", t.BoardID).
			UpdateColumn("topics_count", gorm.Expr("topics_count - 1")).Error
	})
	if err != nil {
		return "", err
	}
	_ = s.rdb.Del(ctx, "kubbs:cache:stats", hotTagsCacheKey).Err()
	return boardSlug, nil
}

// UpdateOwnReply 校验作者身份与敏感词后更新自己发表的回复内容并重新渲染安全 HTML。
func (s *ForumService) UpdateOwnReply(ctx context.Context, userID, replyID uint64, contentMD string) (*model.Reply, error) {
	contentMD = strings.TrimSpace(contentMD)
	if len([]rune(contentMD)) < 2 {
		return nil, fmt.Errorf("%w: 回复内容不能少于 2 个字", ErrInvalidInput)
	}
	if s.siteSvc != nil {
		var err error
		if contentMD, err = s.siteSvc.FilterSensitive(ctx, contentMD); err != nil {
			return nil, err
		}
	}

	var r model.Reply
	if err := s.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", replyID).First(&r).Error; err != nil {
		return nil, ErrNotFound
	}
	if r.UserID != userID {
		return nil, ErrForbidden
	}
	now := time.Now()
	html := s.md.RenderSafeHTML(contentMD)
	if err := s.db.WithContext(ctx).Model(&model.Reply{}).Where("id = ?", replyID).Updates(map[string]any{
		"content_md":   contentMD,
		"content_html": html,
		"updated_at":   now,
	}).Error; err != nil {
		return nil, err
	}
	r.ContentMD = contentMD
	r.ContentHTML = html
	r.UpdatedAt = now
	return &r, nil
}

// DeleteOwnReply 校验作者身份后在事务内软删除回复，扣减主题回复数并清理关联的最佳答案标记。
func (s *ForumService) DeleteOwnReply(ctx context.Context, userID, replyID uint64) error {
	now := time.Now()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var r model.Reply
		if err := tx.Where("id = ? AND deleted_at IS NULL", replyID).First(&r).Error; err != nil {
			return ErrNotFound
		}
		if r.UserID != userID {
			return ErrForbidden
		}
		if err := tx.Model(&model.Reply{}).Where("id = ?", r.ID).Updates(map[string]any{
			"deleted_at": now,
			"updated_at": now,
		}).Error; err != nil {
			return err
		}
		_ = tx.Model(&model.Thread{}).Where("id = ? AND replies_count > 0", r.ThreadID).
			UpdateColumn("replies_count", gorm.Expr("replies_count - 1")).Error
		_ = tx.Model(&model.Thread{}).Where("id = ? AND accepted_reply_id = ?", r.ThreadID, r.ID).
			Update("accepted_reply_id", nil).Error
		return nil
	})
}

// AcceptBestAnswer 由楼主在事务内采纳或取消最佳答案，自动结算悬赏或首次采纳奖励并通知答主。
func (s *ForumService) AcceptBestAnswer(ctx context.Context, userID, threadID, replyID uint64) (bool, error) {
	now := time.Now()
	var rewardedUserID uint64
	var rewarded bool

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var t model.Thread
		if err := tx.Where("id = ? AND deleted_at IS NULL", threadID).First(&t).Error; err != nil {
			return ErrNotFound
		}
		if t.UserID != userID {
			return fmt.Errorf("%w: 仅楼主可以采纳最佳答案", ErrForbidden)
		}
		if t.BountyCoins > 0 && t.BountyPaid {
			return fmt.Errorf("%w: 该悬赏帖已发放赏金，不可取消或更改最佳答案", ErrConflict)
		}
		if replyID == 0 {
			return tx.Model(&model.Thread{}).Where("id = ?", t.ID).Updates(map[string]any{
				"accepted_reply_id": nil,
				"updated_at":        now,
			}).Error
		}
		var r model.Reply
		if err := tx.Where("id = ? AND thread_id = ? AND deleted_at IS NULL", replyID, threadID).First(&r).Error; err != nil {
			return ErrNotFound
		}
		if r.UserID == userID {
			return fmt.Errorf("%w: 不能采纳自己的回复为最佳答案", ErrInvalidInput)
		}

		updates := map[string]any{
			"accepted_reply_id": r.ID,
			"updated_at":        now,
		}
		var notifyContent string
		if t.BountyCoins > 0 {
			updates["bounty_paid"] = true
			if _, err := adjustCoinsTx(tx, r.UserID, int(t.BountyCoins), "bounty_win", &t.ID, fmt.Sprintf("回答被采纳获得《%s》悬赏铜币", t.Title), now); err != nil {
				return err
			}
			_, _ = grantReputationTx(ctx, tx, s.rdb, r.UserID, 15, false, now)
			rewarded = true
			notifyContent = fmt.Sprintf("恭喜！你的回答被采纳为最佳答案，已自动发放 %d 悬赏铜币与 +15 威望。", t.BountyCoins)
		} else {
			// Normal thread: award +10 coins & +10 reputation only once per thread
			var already int64
			_ = tx.Model(&model.CoinLog{}).Where("biz_type = ? AND biz_id = ?", "best_answer", t.ID).Count(&already).Error
			if already == 0 {
				if _, err := adjustCoinsTx(tx, r.UserID, 10, "best_answer", &t.ID, fmt.Sprintf("回复被采纳为《%s》最佳答案", t.Title), now); err != nil {
					return err
				}
				_, _ = grantReputationTx(ctx, tx, s.rdb, r.UserID, 10, false, now)
				rewarded = true
			}
			notifyContent = "感谢你的热心解答，该回复已置顶高亮展示（首次采纳奖励 +10 铜币、+10 威望）。"
		}

		if err := tx.Model(&model.Thread{}).Where("id = ?", t.ID).Updates(updates).Error; err != nil {
			return err
		}

		rewardedUserID = r.UserID
		return tx.Create(&model.Notification{
			UserID:    r.UserID,
			ActorID:   &userID,
			Type:      "system",
			Title:     fmt.Sprintf("你在《%s》中的 #%d 楼回复被楼主采纳为最佳答案！", t.Title, r.FloorNum),
			Content:   notifyContent,
			Link:      fmt.Sprintf("/t/%d?floor=%d#floor-%d", t.ID, r.FloorNum, r.FloorNum),
			IsRead:    false,
			CreatedAt: now,
		}).Error
	})
	if err != nil {
		return false, err
	}
	if rewardedUserID > 0 {
		invalidateUnreadCache(ctx, s.rdb, rewardedUserID)
	}
	return rewarded, nil
}

// CountUserContent 统计指定用户未删除的主题总数与回复总数。
func (s *ForumService) CountUserContent(ctx context.Context, userID uint64) (threadsCount, repliesCount int64) {
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).
		Where("user_id = ? AND deleted_at IS NULL", userID).Count(&threadsCount).Error
	_ = s.db.WithContext(ctx).Model(&model.Reply{}).
		Where("user_id = ? AND deleted_at IS NULL", userID).Count(&repliesCount).Error
	return
}

// ListUserThreads 按发布时间倒序分页查询指定用户的主题列表并补全投票标记。
func (s *ForumService) ListUserThreads(ctx context.Context, userID uint64, page, pageSize int) ([]model.Thread, int64) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 50 {
		pageSize = 20
	}
	var total int64
	q := s.db.WithContext(ctx).Model(&model.Thread{}).Where("user_id = ? AND deleted_at IS NULL", userID)
	_ = q.Count(&total).Error
	var list []model.Thread
	_ = s.db.WithContext(ctx).Preload("Board").Preload("Author").Preload("LastReplyUser").
		Where("user_id = ? AND deleted_at IS NULL", userID).
		Order("created_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&list).Error
	s.attachPollFlags(ctx, list)
	return list, total
}

// ListUserReplies 按回复时间倒序分页查询指定用户的回复列表并预加载所属主题。
func (s *ForumService) ListUserReplies(ctx context.Context, userID uint64, page, pageSize int) ([]model.Reply, int64) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 50 {
		pageSize = 20
	}
	var total int64
	_ = s.db.WithContext(ctx).Model(&model.Reply{}).
		Where("user_id = ? AND deleted_at IS NULL", userID).Count(&total).Error
	var list []model.Reply
	_ = s.db.WithContext(ctx).Preload("Thread").
		Where("user_id = ? AND deleted_at IS NULL", userID).
		Order("created_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&list).Error
	return list, total
}

// ListUserBookmarks 按收藏时间倒序分页查询指定用户收藏的主题列表并补全投票标记。
func (s *ForumService) ListUserBookmarks(ctx context.Context, userID uint64, page, pageSize int) ([]model.Thread, int64) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 50 {
		pageSize = 20
	}
	var total int64
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).
		Joins("JOIN bookmarks ON bookmarks.thread_id = threads.id").
		Where("bookmarks.user_id = ? AND threads.deleted_at IS NULL", userID).
		Count(&total).Error
	var list []model.Thread
	_ = s.db.WithContext(ctx).Preload("Board").Preload("Author").Preload("LastReplyUser").
		Joins("JOIN bookmarks ON bookmarks.thread_id = threads.id").
		Where("bookmarks.user_id = ? AND threads.deleted_at IS NULL", userID).
		Order("bookmarks.created_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&list).Error
	s.attachPollFlags(ctx, list)
	return list, total
}
