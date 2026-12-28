package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"kubbsv2/internal/model"
)

type ForumService struct {
	db              *gorm.DB
	rdb             *redis.Client
	md              *MarkdownRenderer
	siteSvc         *SiteService
	rbacSvc         *RBACService
	onlineWindow    time.Duration
	viewDedupWindow time.Duration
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

// NewForumService 创建论坛核心业务服务实例，整合数据库、Redis、Markdown 渲染与站点配置服务。
func NewForumService(db *gorm.DB, rdb *redis.Client, md *MarkdownRenderer, siteSvc *SiteService) *ForumService {
	return &ForumService{
		db:              db,
		rdb:             rdb,
		md:              md,
		siteSvc:         siteSvc,
		onlineWindow:    DefaultOnlineWindow,
		viewDedupWindow: DefaultViewDedupWindow,
	}
}

// SetRuntimeWindows 配置在线活跃判定窗口与浏览去重窗口（分钟），小于等于 0 时保持默认值。
func (s *ForumService) SetRuntimeWindows(onlineMin, dedupMin int) {
	if onlineMin > 0 {
		s.onlineWindow = time.Duration(onlineMin) * time.Minute
	}
	if dedupMin > 0 {
		s.viewDedupWindow = time.Duration(dedupMin) * time.Minute
	}
}

// SetRBACService 注入 RBAC 权限服务，用于版块发帖与回帖的全局版务豁免判定。
func (s *ForumService) SetRBACService(rbac *RBACService) {
	s.rbacSvc = rbac
}

// siteCfg 读取当前站点配置。
func (s *ForumService) siteCfg(ctx context.Context) SiteConfig {
	return s.siteSvc.GetConfig(ctx)
}

// RenderPreviewHTML 将发帖或回复的 Markdown 原文渲染为安全过滤后的预览 HTML（含隐藏内容块预览卡片）。
func (s *ForumService) RenderPreviewHTML(contentMD string) string {
	return RenderThreadContentForViewer(s.md, 0, contentMD, HiddenViewState{IsPreview: true})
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

	// 统计各版块今日新增主题数
	todayStart := startOfLocalDay(time.Now())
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
	attachBoardModerators(ctx, s.db, boards)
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
	todayStart := startOfLocalDay(time.Now())
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).
		Where("board_id = ? AND deleted_at IS NULL AND created_at >= ?", b.ID, todayStart).
		Count(&b.TodayCount).Error
	tmp := []model.Board{b}
	attachBoardModerators(ctx, s.db, tmp)
	b.Moderators = tmp[0].Moderators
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
	if f.PageSize <= 0 || f.PageSize > model.MaxListPageSize {
		f.PageSize = 20
	}

	q := s.db.WithContext(ctx).Model(&model.Thread{}).
		Joins("JOIN boards ON boards.id = threads.board_id").
		Where("threads.deleted_at IS NULL AND boards.is_hidden = 0")
	if f.BoardID > 0 {
		q = q.Where("threads.board_id = ?", f.BoardID)
	}
	if f.Category != "" && f.Category != "all" {
		q = q.Where("boards.category = ?", f.Category)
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
		cfg := s.siteCfg(ctx)
		q = q.Where("threads.replies_count >= ? OR threads.views_count >= ?", cfg.HotRepliesThreshold, cfg.HotViewsThreshold)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + escapeLikeKeyword(kw) + "%"
		q = q.Joins("LEFT JOIN users u_search ON u_search.id = threads.user_id").
			Where("threads.title LIKE ? OR threads.content_html LIKE ? OR u_search.username LIKE ?", like, like, like)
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
	err := q.Omit("ContentMD", "ContentHTML").
		Preload("Board").
		Preload("Author").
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

// GetThreadDetail 查询主题详情与分页回复列表，并附带当前浏览者的点赞与收藏状态。
func (s *ForumService) GetThreadDetail(ctx context.Context, threadID uint64, viewerID uint64, sort string, page, pageSize int) (*model.Thread, []model.Reply, int64, int, bool, bool, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > model.MaxReplyPageSize {
		pageSize = 20
	}

	var t model.Thread
	err := s.db.WithContext(ctx).
		Preload("Board").
		Preload("Author").
		Where("id = ? AND deleted_at IS NULL", threadID).
		First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, 0, 1, false, false, ErrNotFound
	}
	if err != nil {
		return nil, nil, 0, 1, false, false, err
	}
	if t.Board.ID == 0 || t.Board.IsHidden {
		return nil, nil, 0, 1, false, false, ErrNotFound
	}
	t.ParseTags()

	rqBase := s.db.WithContext(ctx).Model(&model.Reply{}).Where("thread_id = ?", threadID)
	if sort == "hot" {
		rqBase = rqBase.Where("deleted_at IS NULL")
	} else if sort == "author" {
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
		Preload("QuoteReply").
		Preload("QuoteReply.Author").
		Where("thread_id = ?", threadID)

	switch sort {
	case "desc":
		rq = rq.Order("floor_num DESC")
	case "hot":
		rq = rq.Where("deleted_at IS NULL").Order("likes_count DESC, tips_total DESC, floor_num ASC")
	case "author":
		rq = rq.Where("user_id = ?", t.UserID).Order("floor_num ASC")
	default:
		rq = rq.Order("floor_num ASC")
	}

	var replies []model.Reply
	if err := rq.Offset((page - 1) * pageSize).Limit(pageSize).Find(&replies).Error; err != nil {
		return nil, nil, 0, 1, false, false, err
	}

	// 已删除回复仅保留楼层与作者占位，彻底清空正文与引用内容，避免原文泄露。
	for i := range replies {
		if replies[i].DeletedAt != nil {
			replies[i].ContentMD = ""
			replies[i].ContentHTML = ""
			replies[i].QuoteReplyID = nil
			replies[i].QuoteReply = nil
			continue
		}
		if replies[i].QuoteReply != nil && replies[i].QuoteReply.DeletedAt != nil {
			replies[i].QuoteReply.ContentMD = ""
			replies[i].QuoteReply.ContentHTML = ""
		}
	}

	var liked, bookmarked bool
	if viewerID > 0 {
		var c int64
		_ = s.db.WithContext(ctx).Model(&model.ThreadLike{}).Where("user_id = ? AND thread_id = ?", viewerID, threadID).Count(&c).Error
		liked = c > 0
		_ = s.db.WithContext(ctx).Model(&model.Bookmark{}).Where("user_id = ? AND thread_id = ?", viewerID, threadID).Count(&c).Error
		bookmarked = c > 0

		replyIDs := make([]uint64, 0, len(replies))
		for _, r := range replies {
			if r.DeletedAt == nil {
				replyIDs = append(replyIDs, r.ID)
			}
		}
		if len(replyIDs) > 0 {
			var rLikes []model.ReplyLike
			_ = s.db.WithContext(ctx).Where("user_id = ? AND reply_id IN ?", viewerID, replyIDs).Find(&rLikes).Error
			rLikeMap := make(map[uint64]bool, len(rLikes))
			for _, rl := range rLikes {
				rLikeMap[rl.ReplyID] = true
			}
			for i := range replies {
				if replies[i].DeletedAt == nil {
					replies[i].Liked = rLikeMap[replies[i].ID]
				}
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
	q := s.db.WithContext(ctx).Model(&model.Reply{}).Where("thread_id = ?", threadID)
	if sort == "desc" {
		q = q.Where("floor_num > ?", floorNum)
	} else {
		q = q.Where("floor_num < ?", floorNum)
	}
	var before int64
	_ = q.Count(&before).Error
	return int(before/int64(pageSize)) + 1
}

// validateThreadInput 统一校验并清洗主题标题与 Markdown 正文长度。
func validateThreadInput(title, contentMD string) (string, string, error) {
	title = strings.TrimSpace(title)
	contentMD = strings.TrimSpace(contentMD)
	if len([]rune(title)) < model.ThreadTitleMinRunes || len([]rune(title)) > model.ThreadTitleMaxRunes || len([]rune(contentMD)) < model.ThreadContentMinRunes {
		return "", "", fmt.Errorf("%w: 标题需 %d~%d 字，正文不少于 %d 字", ErrInvalidInput, model.ThreadTitleMinRunes, model.ThreadTitleMaxRunes, model.ThreadContentMinRunes)
	}
	return title, contentMD, nil
}

// sanitizeThreadTags 清洗主题标签列表，去重并限制最多保留 MaxThreadTags 个非空标签。
func sanitizeThreadTags(tags []string) []string {
	cleanTags := make([]string, 0, model.MaxThreadTags)
	seen := make(map[string]bool, model.MaxThreadTags)
	for _, tg := range tags {
		tg = strings.TrimSpace(tg)
		if tg == "" || seen[tg] {
			continue
		}
		runes := []rune(tg)
		if len(runes) > model.MaxTagRunes {
			tg = string(runes[:model.MaxTagRunes])
		}
		seen[tg] = true
		cleanTags = append(cleanTags, tg)
		if len(cleanTags) >= model.MaxThreadTags {
			break
		}
	}
	return cleanTags
}

// CreateThread 校验输入与敏感词后在事务内创建主题、托管悬赏、创建投票、发放奖励并通知 @ 提及用户。
func (s *ForumService) CreateThread(ctx context.Context, userID uint64, boardSlug, title, contentMD string, tags []string, pollIn *PollInput, bountyCoins uint) (*model.Thread, error) {
	if err := ensureUserCanSpeak(ctx, s.db, userID); err != nil {
		return nil, err
	}
	if !model.IsValidBountyTier(bountyCoins) {
		return nil, fmt.Errorf("%w: 悬赏金额仅支持 0 / 20 / 50 / 100 酷币", ErrInvalidInput)
	}
	var err error
	title, contentMD, err = validateThreadInput(title, contentMD)
	if err != nil {
		return nil, err
	}
	if title, err = s.siteSvc.FilterSensitive(ctx, title); err != nil {
		return nil, err
	}
	if contentMD, err = s.siteSvc.FilterSensitive(ctx, contentMD); err != nil {
		return nil, err
	}

	var cleanPollOpts []string
	if pollIn != nil && strings.TrimSpace(pollIn.Title) != "" {
		for _, opt := range pollIn.Options {
			opt = strings.TrimSpace(opt)
			if opt != "" && len(cleanPollOpts) < model.MaxPollOptions {
				cleanPollOpts = append(cleanPollOpts, opt)
			}
		}
		if len(cleanPollOpts) < model.MinPollOptions {
			return nil, fmt.Errorf("%w: 投票至少需要 %d 个有效选项", ErrInvalidInput, model.MinPollOptions)
		}
	}

	var board model.Board
	if err := s.db.WithContext(ctx).Where("slug = ? AND is_hidden = 0", boardSlug).First(&board).Error; err != nil {
		return nil, ErrNotFound
	}
	if err := s.checkUserCanPostBoard(ctx, userID, &board); err != nil {
		return nil, err
	}

	cleanTags := sanitizeThreadTags(tags)
	tagsBytes, _ := json.Marshal(cleanTags)

	cfg := s.siteCfg(ctx)
	postCoins := cfg.PostCoins

	now := time.Now()
	coverThumb, imageCount := extractPublicImageSummary(contentMD)
	t := model.Thread{
		BoardID:     board.ID,
		UserID:      userID,
		Title:       title,
		ContentMD:   contentMD,
		ContentHTML: s.md.RenderSafeHTML(StripHiddenBlocks(contentMD)),
		TagsJSON:    tagsBytes,
		CoverThumb:  coverThumb,
		ImageCount:  imageCount,
		BountyCoins: bountyCoins,
		BountyPaid:  false,
		BumpedAt:    now,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	var mentionedIDs []uint64
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&t).Error; err != nil {
			return err
		}
		if bountyCoins > 0 {
			if _, err := adjustCoinsTx(tx, userID, -int(bountyCoins), "bounty_escrow", &t.ID, fmt.Sprintf("发布悬赏主题《%s》托管酷币", t.Title), now); err != nil {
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
		boardUpdate := tx.Model(&model.Board{}).Where("id = ?", board.ID).Updates(map[string]any{
			"topics_count": gorm.Expr("topics_count + 1"),
			"updated_at":   now,
		})
		if boardUpdate.Error != nil {
			return boardUpdate.Error
		}
		if boardUpdate.RowsAffected == 0 {
			return ErrNotFound
		}
		if postCoins > 0 {
			if _, err := adjustCoinsTx(tx, userID, postCoins, "post", &t.ID, "发表新主题奖励", now); err != nil {
				return err
			}
		}
		if up, err := grantReputationTx(ctx, tx, s.rdb, userID, cfg.PostRep, cfg.DailyRepCap, now); err != nil {
			return err
		} else if up {
			mentionedIDs = append(mentionedIDs, userID)
		}

		ids, err := notifyMentionsTx(tx, userID, nil, StripHiddenBlocks(contentMD), fmt.Sprintf("在主题《%s》中提到了你", t.Title), fmt.Sprintf("/t/%d", t.ID), now)
		if err != nil {
			return err
		}
		mentionedIDs = append(mentionedIDs, ids...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, uid := range mentionedIDs {
		invalidateUnreadCache(ctx, s.rdb, uid)
	}
	invalidateForumMetaCaches(ctx, s.rdb)
	return &t, nil
}

// UpdateThread 校验作者权限、输入规范与敏感词后在事务内更新主题内容及可见版块归属，并同步版块计数与热标签缓存。
func (s *ForumService) UpdateThread(ctx context.Context, userID uint64, threadID uint64, boardSlug, title, contentMD string, tags []string) (*model.Thread, error) {
	if err := ensureUserCanSpeak(ctx, s.db, userID); err != nil {
		return nil, err
	}
	var err error
	title, contentMD, err = validateThreadInput(title, contentMD)
	if err != nil {
		return nil, err
	}
	if title, err = s.siteSvc.FilterSensitive(ctx, title); err != nil {
		return nil, err
	}
	if contentMD, err = s.siteSvc.FilterSensitive(ctx, contentMD); err != nil {
		return nil, err
	}
	var t model.Thread
	if err := s.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", threadID).First(&t).Error; err != nil {
		return nil, ErrNotFound
	}
	if t.UserID != userID {
		return nil, ErrForbidden
	}

	var board model.Board
	if err := s.db.WithContext(ctx).Where("slug = ? AND is_hidden = 0", boardSlug).First(&board).Error; err != nil {
		return nil, ErrNotFound
	}
	if t.BoardID != board.ID {
		if err := s.checkUserCanPostBoard(ctx, userID, &board); err != nil {
			return nil, err
		}
	}

	tagsBytes, _ := json.Marshal(sanitizeThreadTags(tags))
	coverThumb, imageCount := extractPublicImageSummary(contentMD)
	now := time.Now()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Thread{}).Where("id = ?", threadID).Updates(map[string]any{
			"board_id":     board.ID,
			"title":        title,
			"content_md":   contentMD,
			"content_html": s.md.RenderSafeHTML(StripHiddenBlocks(contentMD)),
			"tags_json":    tagsBytes,
			"cover_thumb":  coverThumb,
			"image_count":  imageCount,
			"updated_at":   now,
		}).Error; err != nil {
			return err
		}
		if t.BoardID != board.ID {
			if err := tx.Model(&model.Board{}).Where("id = ? AND topics_count > 0", t.BoardID).Updates(map[string]any{
				"topics_count": gorm.Expr("topics_count - 1"),
				"updated_at":   now,
			}).Error; err != nil {
				return err
			}
			boardUpdate := tx.Model(&model.Board{}).Where("id = ?", board.ID).Updates(map[string]any{
				"topics_count": gorm.Expr("topics_count + 1"),
				"updated_at":   now,
			})
			if boardUpdate.Error != nil {
				return boardUpdate.Error
			}
			if boardUpdate.RowsAffected == 0 {
				return ErrNotFound
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, hotTagsCacheKey).Err()
	}
	return &t, nil
}

// CreateReply 校验输入与锁定状态后在事务内发表回复、更新主题活跃信息、发放奖励并通知相关用户。
func (s *ForumService) CreateReply(ctx context.Context, userID uint64, threadID uint64, quoteReplyID *uint64, contentMD string) (*model.Reply, error) {
	if err := ensureUserCanSpeak(ctx, s.db, userID); err != nil {
		return nil, err
	}
	contentMD = strings.TrimSpace(contentMD)
	if len([]rune(contentMD)) < model.ReplyContentMinRunes {
		return nil, fmt.Errorf("%w: 回复内容不能少于 %d 个字", ErrInvalidInput, model.ReplyContentMinRunes)
	}
	var err error
	if contentMD, err = s.siteSvc.FilterSensitive(ctx, contentMD); err != nil {
		return nil, err
	}

	cfg := s.siteCfg(ctx)
	replyCoins := cfg.ReplyCoins

	now := time.Now()
	var reply model.Reply
	var threadTitle string
	var threadAuthorID uint64
	var quotedUserID uint64
	var mentionedIDs []uint64

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var t model.Thread
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND deleted_at IS NULL", threadID).First(&t).Error; err != nil {
			return ErrNotFound
		}
		if t.IsLocked {
			return fmt.Errorf("%w: 该主题已锁定，禁止回复", ErrForbidden)
		}
		var board model.Board
		if err := tx.Select("id, name, allow_reply, is_hidden").First(&board, t.BoardID).Error; err != nil || board.IsHidden {
			return ErrNotFound
		}
		if !board.AllowReply {
			if err := s.checkUserCanReplyBoard(ctx, userID, &board); err != nil {
				return err
			}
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
		if err := tx.Model(&model.Reply{}).Where("thread_id = ?", threadID).
			Select("COALESCE(MAX(floor_num), 1)").Scan(&maxFloor).Error; err != nil {
			return err
		}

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
		if up, err := grantReputationTx(ctx, tx, s.rdb, userID, cfg.ReplyRep, cfg.DailyRepCap, now); err != nil {
			return err
		} else if up {
			mentionedIDs = append(mentionedIDs, userID)
		}

		var actor model.User
		if err := tx.Select("username").First(&actor, userID).Error; err != nil {
			return err
		}
		link := fmt.Sprintf("/t/%d?floor=%d#floor-%d", threadID, reply.FloorNum, reply.FloorNum)

		excluded := map[uint64]bool{userID: true}
		if threadAuthorID != userID {
			excluded[threadAuthorID] = true
			if err := tx.Create(&model.Notification{
				UserID:    threadAuthorID,
				ActorID:   &userID,
				Type:      "reply",
				Title:     fmt.Sprintf("%s 回复了你的主题《%s》", actor.Username, threadTitle),
				Link:      link,
				IsRead:    false,
				CreatedAt: now,
			}).Error; err != nil {
				return err
			}
		}
		if quotedUserID > 0 && quotedUserID != userID && quotedUserID != threadAuthorID {
			excluded[quotedUserID] = true
			if err := tx.Create(&model.Notification{
				UserID:    quotedUserID,
				ActorID:   &userID,
				Type:      "quote",
				Title:     fmt.Sprintf("%s 在《%s》中引用回复了你", actor.Username, threadTitle),
				Link:      link,
				IsRead:    false,
				CreatedAt: now,
			}).Error; err != nil {
				return err
			}
		}
		ids, err := notifyMentionsTx(tx, userID, excluded, contentMD, fmt.Sprintf("在《%s》的回复中提到了你", threadTitle), link, now)
		if err != nil {
			return err
		}
		mentionedIDs = append(mentionedIDs, ids...)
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
func notifyMentionsTx(tx *gorm.DB, actorID uint64, excluded map[uint64]bool, contentMD, suffix, link string, now time.Time) ([]uint64, error) {
	names := ExtractMentions(contentMD)
	if len(names) == 0 {
		return nil, nil
	}
	var actor model.User
	if err := tx.Select("username").First(&actor, actorID).Error; err != nil {
		return nil, err
	}

	var targets []model.User
	if err := tx.Select("id, username").Where("username IN ?", names).Find(&targets).Error; err != nil {
		return nil, err
	}
	notified := make([]uint64, 0, len(targets))
	for _, u := range targets {
		if u.ID == actorID || (excluded != nil && excluded[u.ID]) {
			continue
		}
		if err := tx.Create(&model.Notification{
			UserID:    u.ID,
			ActorID:   &actorID,
			Type:      "mention",
			Title:     fmt.Sprintf("%s %s", actor.Username, suffix),
			Link:      link,
			IsRead:    false,
			CreatedAt: now,
		}).Error; err != nil {
			return nil, err
		}
		notified = append(notified, u.ID)
	}
	return notified, nil
}

// lockVisibleReply 同时锁定回复和所属主题，避免下架或版块隐藏后继续互动。
func lockVisibleReply(tx *gorm.DB, id uint64) (model.Reply, error) {
	var r model.Reply
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Joins("JOIN threads ON threads.id = replies.thread_id AND threads.deleted_at IS NULL").
		Joins("JOIN boards ON boards.id = threads.board_id AND boards.is_hidden = 0").
		Where("replies.id = ? AND replies.deleted_at IS NULL", id).
		First(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r, ErrNotFound
	}
	return r, err
}

func lockVisibleThread(tx *gorm.DB, id uint64) (model.Thread, error) {
	var t model.Thread
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Joins("JOIN boards ON boards.id = threads.board_id AND boards.is_hidden = 0").
		Where("threads.id = ? AND threads.deleted_at IS NULL", id).
		First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return t, ErrNotFound
	}
	return t, err
}

func (s *ForumService) ToggleLikeThread(ctx context.Context, userID, threadID uint64) (bool, uint, error) {
	return s.toggleLike(ctx, userID, threadID, false)
}

func (s *ForumService) ToggleLikeReply(ctx context.Context, userID, replyID uint64) (bool, uint, error) {
	return s.toggleLike(ctx, userID, replyID, true)
}

// toggleLike 先锁定可见内容，再同步点赞记录和计数。取消点赞不扣回威望。
func (s *ForumService) toggleLike(ctx context.Context, userID, id uint64, isReply bool) (bool, uint, error) {
	now := time.Now()
	cfg := s.siteCfg(ctx)
	var liked, up bool
	var count uint
	var author uint64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var target, like any
		if isReply {
			r, err := lockVisibleReply(tx.Select("replies.id,replies.user_id,replies.likes_count"), id)
			if err != nil {
				return err
			}
			target, author, count = &r, r.UserID, r.LikesCount
			like = &model.ReplyLike{UserID: userID, ReplyID: id, CreatedAt: now}
		} else {
			t, err := lockVisibleThread(tx.Select("threads.id,threads.user_id,threads.likes_count"), id)
			if err != nil {
				return err
			}
			target, author, count = &t, t.UserID, t.LikesCount
			like = &model.ThreadLike{UserID: userID, ThreadID: id, CreatedAt: now}
		}
		res := tx.Delete(like)
		if res.Error != nil {
			return res.Error
		}
		liked = res.RowsAffected == 0
		if liked {
			if err := tx.Create(like).Error; err != nil {
				return err
			}
			count++
		} else if count > 0 {
			count--
		}
		if err := tx.Model(target).Updates(map[string]any{"likes_count": count, "updated_at": now}).Error; err != nil {
			return err
		}
		if liked && author != userID && cfg.LikeRep > 0 {
			var err error
			up, err = grantReputationTx(ctx, tx, s.rdb, author, cfg.LikeRep, cfg.DailyRepCap, now, fmt.Sprintf("%t:%d:%d", isReply, id, userID))
			return err
		}
		return nil
	})
	if err == nil && up {
		invalidateUnreadCache(ctx, s.rdb, author)
	}
	return liked, count, err
}

func (s *ForumService) ToggleBookmark(ctx context.Context, userID, threadID uint64) (bool, error) {
	var added bool
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := lockVisibleThread(tx.Select("threads.id"), threadID); err != nil {
			return err
		}
		b := model.Bookmark{UserID: userID, ThreadID: threadID, CreatedAt: time.Now()}
		res := tx.Delete(&b)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			return nil
		}
		added = true
		return tx.Create(&b).Error
	})
	return added, err
}

// GetAcceptedReply 根据被采纳回复 ID 查询最佳答案详情并预加载作者及佩戴勋章。
func (s *ForumService) GetAcceptedReply(ctx context.Context, replyID *uint64) *model.Reply {
	if replyID == nil || *replyID == 0 {
		return nil
	}
	var r model.Reply
	if err := s.db.WithContext(ctx).
		Preload("Author").
		Where("id = ? AND deleted_at IS NULL", *replyID).
		First(&r).Error; err != nil {
		return nil
	}
	return &r
}

// DeleteOwnThread 校验作者身份后在事务内软删除主题、退还未结算悬赏酷币并扣减版块主题计数。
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
		reason := fmt.Sprintf("删除未结悬赏主题《%s》退还酷币", t.Title)
		return softDeleteThreadTx(tx, &t, reason, now)
	})
	if err != nil {
		return "", err
	}
	invalidateForumMetaCaches(ctx, s.rdb)
	return boardSlug, nil
}

// UpdateOwnReply 校验作者身份与敏感词后更新自己发表的回复内容并重新渲染安全 HTML。
func (s *ForumService) UpdateOwnReply(ctx context.Context, userID, replyID uint64, contentMD string) (*model.Reply, error) {
	if err := ensureUserCanSpeak(ctx, s.db, userID); err != nil {
		return nil, err
	}
	contentMD = strings.TrimSpace(contentMD)
	if len([]rune(contentMD)) < model.ReplyContentMinRunes {
		return nil, fmt.Errorf("%w: 回复内容不能少于 %d 个字", ErrInvalidInput, model.ReplyContentMinRunes)
	}
	var err error
	if contentMD, err = s.siteSvc.FilterSensitive(ctx, contentMD); err != nil {
		return nil, err
	}

	now := time.Now()
	html := s.md.RenderSafeHTML(contentMD)
	var r model.Reply
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var lockErr error
		r, lockErr = lockVisibleReply(tx, replyID)
		if lockErr != nil {
			return lockErr
		}
		if r.UserID != userID {
			return ErrForbidden
		}
		return tx.Model(&r).Updates(map[string]any{"content_md": contentMD, "content_html": html, "updated_at": now}).Error
	})
	if err != nil {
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
		r, err := lockVisibleReply(tx, replyID)
		if err != nil {
			return err
		}
		if r.UserID != userID {
			return ErrForbidden
		}
		return softDeleteReplyTx(tx, &r, now)
	})
}

// AcceptBestAnswer 由楼主在事务内采纳或取消最佳答案，自动结算悬赏或首次采纳奖励并通知答主与同问用户。
func (s *ForumService) AcceptBestAnswer(ctx context.Context, userID, threadID, replyID uint64) (bool, error) {
	now := time.Now()
	var rewardedUserID uint64
	var meTooNotifyIDs []uint64
	var rewarded bool

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var t model.Thread
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND deleted_at IS NULL", threadID).First(&t).Error; err != nil {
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
		cfg := s.siteCfg(ctx)
		var notifyContent string
		if t.BountyCoins > 0 {
			updates["bounty_paid"] = true
			if _, err := adjustCoinsTx(tx, r.UserID, int(t.BountyCoins), "bounty_win", &t.ID, fmt.Sprintf("回答被采纳获得《%s》悬赏酷币", t.Title), now); err != nil {
				return err
			}
			_, _ = grantReputationTx(ctx, tx, s.rdb, r.UserID, cfg.BountyAcceptRep, 0, now)
			rewarded = true
			notifyContent = fmt.Sprintf("恭喜！你的回答被采纳为最佳答案，已自动发放 %d 悬赏酷币与 +%d 威望。", t.BountyCoins, cfg.BountyAcceptRep)
		} else {
			// 普通主题：每篇主题仅发放一次配置的发帖酷币与威望奖励
			var already int64
			if err := tx.Model(&model.CoinLog{}).Where("biz_type = ? AND biz_id = ?", "best_answer", t.ID).Count(&already).Error; err != nil {
				return err
			}
			if already == 0 && (cfg.AcceptAnswerCoins > 0 || cfg.AcceptAnswerRep > 0) {
				// 只发威望时也保留零额流水，供后续采纳判断是否已发过奖励。
				if _, err := adjustCoinsTx(tx, r.UserID, cfg.AcceptAnswerCoins, "best_answer", &t.ID, fmt.Sprintf("回复被采纳为《%s》最佳答案", t.Title), now); err != nil {
					return err
				}
				if cfg.AcceptAnswerRep > 0 {
					if _, err := grantReputationTx(ctx, tx, s.rdb, r.UserID, cfg.AcceptAnswerRep, 0, now); err != nil {
						return err
					}
				}
				rewarded = true
			}
			notifyContent = "感谢你的热心解答！该回复已标记为最佳答案。"
			if rewarded {
				if cfg.AcceptAnswerCoins > 0 {
					notifyContent += fmt.Sprintf("获得 %d 酷币。", cfg.AcceptAnswerCoins)
				}
				if cfg.AcceptAnswerRep > 0 {
					notifyContent += fmt.Sprintf("获得 %d 威望。", cfg.AcceptAnswerRep)
				}
			}
		}

		if err := tx.Model(&model.Thread{}).Where("id = ?", t.ID).Updates(updates).Error; err != nil {
			return err
		}

		rewardedUserID = r.UserID
		if err := tx.Create(&model.Notification{
			UserID:    r.UserID,
			ActorID:   &userID,
			Type:      "system",
			Title:     fmt.Sprintf("你在《%s》中的 #%d 楼回复被楼主采纳为最佳答案！", t.Title, r.FloorNum),
			Content:   notifyContent,
			Link:      fmt.Sprintf("/t/%d?floor=%d#floor-%d", t.ID, r.FloorNum, r.FloorNum),
			IsRead:    false,
			CreatedAt: now,
		}).Error; err != nil {
			return err
		}

		// 通知所有点过“同问”的坛友（排除楼主和答主）
		var meTooUserIDs []uint64
		if err := tx.Model(&model.ThreadMeToo{}).
			Where("thread_id = ? AND user_id NOT IN ?", t.ID, []uint64{userID, r.UserID}).
			Pluck("user_id", &meTooUserIDs).Error; err != nil {
			return err
		}
		for _, uid := range meTooUserIDs {
			if err := tx.Create(&model.Notification{
				UserID:    uid,
				ActorID:   &userID,
				Type:      "system",
				Title:     fmt.Sprintf("你同问的《%s》已有最佳答案", t.Title),
				Content:   fmt.Sprintf("楼主已采纳 #%d 楼作为最佳答案，点击即可直达查看解决方案。", r.FloorNum),
				Link:      fmt.Sprintf("/t/%d?floor=%d#floor-%d", t.ID, r.FloorNum, r.FloorNum),
				IsRead:    false,
				CreatedAt: now,
			}).Error; err != nil {
				return err
			}
			meTooNotifyIDs = append(meTooNotifyIDs, uid)
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	if rewardedUserID > 0 {
		invalidateUnreadCache(ctx, s.rdb, rewardedUserID)
	}
	for _, uid := range meTooNotifyIDs {
		invalidateUnreadCache(ctx, s.rdb, uid)
	}
	return rewarded, nil
}

// CountUserContent 统计指定用户未删除的主题总数与回复总数。
func (s *ForumService) CountUserContent(ctx context.Context, userID uint64) (threadsCount, repliesCount int64) {
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).
		Joins("JOIN boards ON boards.id = threads.board_id AND boards.is_hidden = 0").
		Where("threads.user_id = ? AND threads.deleted_at IS NULL", userID).Count(&threadsCount).Error
	_ = s.publicUserReplies(ctx, userID).Count(&repliesCount).Error
	return
}

func (s *ForumService) publicUserReplies(ctx context.Context, userID uint64) *gorm.DB {
	return s.db.WithContext(ctx).Model(&model.Reply{}).
		Joins("JOIN threads ON threads.id = replies.thread_id AND threads.deleted_at IS NULL").
		Joins("JOIN boards ON boards.id = threads.board_id AND boards.is_hidden = 0").
		Where("replies.user_id = ? AND replies.deleted_at IS NULL", userID)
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
	q := s.db.WithContext(ctx).Model(&model.Thread{}).
		Joins("JOIN boards ON boards.id = threads.board_id AND boards.is_hidden = 0").
		Where("threads.user_id = ? AND threads.deleted_at IS NULL", userID)
	_ = q.Count(&total).Error
	var list []model.Thread
	_ = s.db.WithContext(ctx).Omit("ContentMD", "ContentHTML").
		Preload("Board").Preload("Author").Preload("LastReplyUser").
		Joins("JOIN boards ON boards.id = threads.board_id AND boards.is_hidden = 0").
		Where("threads.user_id = ? AND threads.deleted_at IS NULL", userID).
		Order("threads.created_at DESC").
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
	_ = s.publicUserReplies(ctx, userID).Count(&total).Error
	var list []model.Reply
	_ = s.publicUserReplies(ctx, userID).
		Preload("Thread", func(db *gorm.DB) *gorm.DB { return db.Omit("ContentMD", "ContentHTML") }).
		Order("replies.created_at DESC, replies.id DESC").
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
		Joins("JOIN boards ON boards.id = threads.board_id AND boards.is_hidden = 0").
		Where("bookmarks.user_id = ? AND threads.deleted_at IS NULL", userID).
		Count(&total).Error
	var list []model.Thread
	_ = s.db.WithContext(ctx).Omit("ContentMD", "ContentHTML").Preload("Board").Preload("Author").Preload("LastReplyUser").
		Joins("JOIN bookmarks ON bookmarks.thread_id = threads.id").
		Joins("JOIN boards ON boards.id = threads.board_id AND boards.is_hidden = 0").
		Where("bookmarks.user_id = ? AND threads.deleted_at IS NULL", userID).
		Order("bookmarks.created_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&list).Error
	s.attachPollFlags(ctx, list)
	return list, total
}
