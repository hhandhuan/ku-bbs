package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"kubbsv2/internal/model"
)

type AdminService struct {
	db   *gorm.DB
	rdb  *redis.Client
	rbac *RBACService
}

type DailyTrendPoint struct {
	DateLabel  string
	Threads    int64
	Replies    int64
	Users      int64
	ThreadsPct int
	RepliesPct int
	UsersPct   int
}

type AdminDashboardData struct {
	TotalUsers   int64
	TotalThreads int64
	TotalReplies int64
	TodayThreads int64
	ActiveAds    int64
	AuditCount   int64
	Trends       []DailyTrendPoint
	RecentLogs   []model.AuditLog
}

// NewAdminService 创建并返回后台管理服务实例。
func NewAdminService(db *gorm.DB, rdb *redis.Client, rbac *RBACService) *AdminService {
	return &AdminService{db: db, rdb: rdb, rbac: rbac}
}

// GetDashboard 汇总后台仪表盘的核心统计指标、近 7 日趋势数据及最近审计日志。
func (s *AdminService) GetDashboard(ctx context.Context) AdminDashboardData {
	var d AdminDashboardData
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	_ = s.db.WithContext(ctx).Model(&model.User{}).Count(&d.TotalUsers).Error
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).Where("deleted_at IS NULL").Count(&d.TotalThreads).Error
	_ = s.db.WithContext(ctx).Model(&model.Reply{}).Where("deleted_at IS NULL").Count(&d.TotalReplies).Error
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).Where("deleted_at IS NULL AND created_at >= ?", todayStart).Count(&d.TodayThreads).Error
	_ = s.db.WithContext(ctx).Model(&model.AdSlot{}).Where("is_active = 1").Count(&d.ActiveAds).Error
	_ = s.db.WithContext(ctx).Model(&model.AuditLog{}).Count(&d.AuditCount).Error
	d.Trends = s.build7DayTrends(ctx, todayStart)
	d.RecentLogs = s.rbac.ListAuditLogs(ctx, "", 10)
	return d
}

// build7DayTrends 统计近 7 日每日新增主题、回复与注册用户数，并计算图表展示百分比。
func (s *AdminService) build7DayTrends(ctx context.Context, todayStart time.Time) []DailyTrendPoint {
	start := todayStart.AddDate(0, 0, -6)
	type dayRow struct {
		Day string
		Cnt int64
	}
	queryDaily := func(table, extraWhere string) map[string]int64 {
		var rows []dayRow
		sql := fmt.Sprintf("SELECT DATE_FORMAT(created_at, '%%Y-%%m-%%d') AS day, COUNT(*) AS cnt FROM %s WHERE created_at >= ? %s GROUP BY day", table, extraWhere)
		_ = s.db.WithContext(ctx).Raw(sql, start).Scan(&rows).Error
		m := make(map[string]int64, len(rows))
		for _, r := range rows {
			m[r.Day] = r.Cnt
		}
		return m
	}

	tMap := queryDaily("threads", "AND deleted_at IS NULL")
	rMap := queryDaily("replies", "AND deleted_at IS NULL")
	uMap := queryDaily("users", "")

	pts := make([]DailyTrendPoint, 0, 7)
	var maxVal int64 = 1
	for i := 0; i < 7; i++ {
		day := start.AddDate(0, 0, i)
		key := day.Format("2006-01-02")
		p := DailyTrendPoint{
			DateLabel: day.Format("01-02"),
			Threads:   tMap[key],
			Replies:   rMap[key],
			Users:     uMap[key],
		}
		if p.Threads > maxVal {
			maxVal = p.Threads
		}
		if p.Replies > maxVal {
			maxVal = p.Replies
		}
		if p.Users > maxVal {
			maxVal = p.Users
		}
		pts = append(pts, p)
	}
	for i := range pts {
		pts[i].ThreadsPct = int(pts[i].Threads * 100 / maxVal)
		pts[i].RepliesPct = int(pts[i].Replies * 100 / maxVal)
		pts[i].UsersPct = int(pts[i].Users * 100 / maxVal)
	}
	return pts
}

// ListDeletedThreads 查询回收站中最近被软删除的最多 50 篇主题。
func (s *AdminService) ListDeletedThreads(ctx context.Context) []model.Thread {
	var list []model.Thread
	_ = s.db.WithContext(ctx).Preload("Board").Preload("Author").
		Where("deleted_at IS NOT NULL").Order("deleted_at DESC").Limit(50).Find(&list).Error
	return list
}

// ListDeletedReplies 查询回收站中最近被软删除的最多 50 条回复。
func (s *AdminService) ListDeletedReplies(ctx context.Context) []model.Reply {
	var list []model.Reply
	_ = s.db.WithContext(ctx).Preload("Author").Preload("Thread").
		Where("deleted_at IS NOT NULL").Order("deleted_at DESC").Limit(50).Find(&list).Error
	return list
}

// RecycleAction 在事务中对回收站中的主题或回复执行恢复或彻底清除操作，并刷新统计缓存与审计日志。
func (s *AdminService) RecycleAction(ctx context.Context, operator *model.User, targetType string, id uint64, action, ip string) error {
	if (targetType != "thread" && targetType != "reply") || (action != "restore" && action != "purge") {
		return ErrInvalidInput
	}
	now := time.Now()
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if targetType == "thread" {
			var t model.Thread
			if err := tx.Where("id = ? AND deleted_at IS NOT NULL", id).First(&t).Error; err != nil {
				return ErrNotFound
			}
			if action == "restore" {
				if err := tx.Model(&model.Thread{}).Where("id = ?", t.ID).Updates(map[string]any{
					"deleted_at": nil,
					"updated_at": now,
				}).Error; err != nil {
					return err
				}
				return tx.Model(&model.Board{}).Where("id = ?", t.BoardID).
					UpdateColumn("topics_count", gorm.Expr("topics_count + 1")).Error
			}
			// purge
			_ = tx.Where("thread_id = ?", t.ID).Delete(&model.Reply{}).Error
			_ = tx.Where("thread_id = ?", t.ID).Delete(&model.ThreadLike{}).Error
			_ = tx.Where("thread_id = ?", t.ID).Delete(&model.Bookmark{}).Error
			return tx.Delete(&t).Error
		}

		var r model.Reply
		if err := tx.Where("id = ? AND deleted_at IS NOT NULL", id).First(&r).Error; err != nil {
			return ErrNotFound
		}
		if action == "restore" {
			if err := tx.Model(&model.Reply{}).Where("id = ?", r.ID).Updates(map[string]any{
				"deleted_at": nil,
				"updated_at": now,
			}).Error; err != nil {
				return err
			}
			return tx.Model(&model.Thread{}).Where("id = ?", r.ThreadID).
				UpdateColumn("replies_count", gorm.Expr("replies_count + 1")).Error
		}
		_ = tx.Where("reply_id = ?", r.ID).Delete(&model.ReplyLike{}).Error
		return tx.Delete(&r).Error
	})
	if err != nil {
		return err
	}
	_ = s.rdb.Del(ctx, "kubbs:cache:stats").Err()
	s.rbac.RecordAuditLog(ctx, operator, PermAdminThreadsManage, "recycle."+targetType+"."+action, targetType, &id,
		fmt.Sprintf("回收站执行 %s (%s #%d)", action, targetType, id), ip)
	return nil
}

// ListUsers 按关键词模糊搜索用户名或邮箱，返回最近注册的最多 50 名用户。
func (s *AdminService) ListUsers(ctx context.Context, keyword string) []model.User {
	q := s.db.WithContext(ctx).Preload("EquippedMedal")
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("username LIKE ? OR email LIKE ?", like, like)
	}
	var users []model.User
	_ = q.Order("id DESC").Limit(50).Find(&users).Error
	return users
}

// UpdateUserStatus 修改指定用户的账号状态（正常/禁言/封禁），禁止修改自身状态并记录审计日志。
func (s *AdminService) UpdateUserStatus(ctx context.Context, operator *model.User, targetID uint64, status int8, ip string) error {
	if status < 1 || status > 3 {
		return ErrInvalidInput
	}
	if operator.ID == targetID {
		return fmt.Errorf("%w: 不能修改自己的账号状态", ErrInvalidInput)
	}
	var target model.User
	if err := s.db.WithContext(ctx).First(&target, targetID).Error; err != nil {
		return ErrNotFound
	}
	if err := s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", targetID).Updates(map[string]any{
		"status":     status,
		"updated_at": time.Now(),
	}).Error; err != nil {
		return err
	}
	labels := map[int8]string{1: "正常", 2: "禁言", 3: "封禁"}
	s.rbac.RecordAuditLog(ctx, operator, PermAdminUsersManage, "user.status", "user", &targetID,
		fmt.Sprintf("将用户「%s」状态修改为：%s", target.Username, labels[status]), ip)
	return nil
}

// AdjustUserCoins 在事务中调整指定用户的铜币余额（单次范围 -10000 ~ +10000）并记录审计日志。
func (s *AdminService) AdjustUserCoins(ctx context.Context, operator *model.User, targetID uint64, delta int, reason, ip string) (uint, error) {
	if delta == 0 || delta > 10000 || delta < -10000 {
		return 0, fmt.Errorf("%w: 单次铜币调整范围为 -10000 ~ +10000", ErrInvalidInput)
	}
	var target model.User
	if err := s.db.WithContext(ctx).First(&target, targetID).Error; err != nil {
		return 0, ErrNotFound
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "管理员后台调整铜币"
	}
	var balance uint
	now := time.Now()
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		balance, txErr = adjustCoinsTx(tx, targetID, delta, "admin_adjust", &operator.ID, reason, now)
		return txErr
	})
	if err != nil {
		return 0, err
	}
	s.rbac.RecordAuditLog(ctx, operator, PermAdminUsersManage, "user.coins", "user", &targetID,
		fmt.Sprintf("调整用户「%s」铜币 %+d（原因：%s），余额 %d", target.Username, delta, reason, balance), ip)
	return balance, nil
}

// ListThreads 按标题关键词搜索未删除主题，按置顶和 ID 降序返回最多 50 篇。
func (s *AdminService) ListThreads(ctx context.Context, keyword string) []model.Thread {
	q := s.db.WithContext(ctx).Preload("Board").Preload("Author").Where("deleted_at IS NULL")
	if kw := strings.TrimSpace(keyword); kw != "" {
		q = q.Where("title LIKE ?", "%"+kw+"%")
	}
	var threads []model.Thread
	_ = q.Order("is_pinned DESC, id DESC").Limit(50).Find(&threads).Error
	return threads
}

// ModerateThread 执行主题管理操作（置顶/精华/锁定/软删除），加精时首次奖励作者威望并记录审计日志。
func (s *AdminService) ModerateThread(ctx context.Context, operator *model.User, threadID uint64, action, ip string) error {
	var t model.Thread
	if err := s.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", threadID).First(&t).Error; err != nil {
		return ErrNotFound
	}
	now := time.Now()
	updates := map[string]any{"updated_at": now}
	detail := ""

	switch action {
	case "toggle_pin":
		next := !t.IsPinned
		updates["is_pinned"] = next
		updates["pinned_until"] = nil
		if next {
			updates["bumped_at"] = now
			detail = fmt.Sprintf("永久置顶主题《%s》", t.Title)
		} else {
			detail = fmt.Sprintf("取消置顶主题《%s》", t.Title)
		}
	case "toggle_digest":
		next := !t.IsDigest
		updates["is_digest"] = next
		if next {
			detail = fmt.Sprintf("设为精华主题《%s》", t.Title)
		} else {
			detail = fmt.Sprintf("取消精华主题《%s》", t.Title)
		}
	case "toggle_lock":
		next := !t.IsLocked
		updates["is_locked"] = next
		if next {
			detail = fmt.Sprintf("锁定主题《%s》禁止回复", t.Title)
		} else {
			detail = fmt.Sprintf("解锁主题《%s》恢复回复", t.Title)
		}
	case "delete":
		updates["deleted_at"] = now
		detail = fmt.Sprintf("删除主题《%s》", t.Title)
	default:
		return ErrInvalidInput
	}

	if err := s.db.WithContext(ctx).Model(&model.Thread{}).Where("id = ?", threadID).Updates(updates).Error; err != nil {
		return err
	}
	if action == "toggle_digest" && !t.IsDigest {
		// Award +20 reputation once per thread when featured as digest
		link := fmt.Sprintf("/t/%d", t.ID)
		var already int64
		_ = s.db.WithContext(ctx).Model(&model.Notification{}).
			Where("user_id = ? AND type = ? AND link = ? AND title LIKE ?", t.UserID, "system", link, "%设为精华%").
			Count(&already).Error
		if already == 0 && t.UserID > 0 {
			_ = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				_, _ = grantReputationTx(ctx, tx, s.rdb, t.UserID, 20, false, now)
				return tx.Create(&model.Notification{
					UserID:    t.UserID,
					ActorID:   &operator.ID,
					Type:      "system",
					Title:     fmt.Sprintf("你的主题《%s》已被设为精华！", t.Title),
					Content:   "感谢你的高质量内容分享，系统已自动奖励 +20 社区威望（不受每日上限限制）。",
					Link:      link,
					IsRead:    false,
					CreatedAt: now,
				}).Error
			})
			invalidateUnreadCache(ctx, s.rdb, t.UserID)
		}
	}
	if action == "delete" {
		_ = s.db.WithContext(ctx).Model(&model.Board{}).
			Where("id = ? AND topics_count > 0", t.BoardID).
			UpdateColumn("topics_count", gorm.Expr("topics_count - 1")).Error
		_ = s.rdb.Del(ctx, "kubbs:cache:stats").Err()
	}

	s.rbac.RecordAuditLog(ctx, operator, PermAdminThreadsManage, "thread."+action, "thread", &threadID, detail, ip)
	return nil
}

// ListAllBoardCategories 查询所有版块分类并统计各分类下的版块数量。
func (s *AdminService) ListAllBoardCategories(ctx context.Context) []model.BoardCategory {
	var cats []model.BoardCategory
	_ = s.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&cats).Error
	type cntRow struct {
		Category string
		Cnt      int64
	}
	var rows []cntRow
	_ = s.db.WithContext(ctx).Model(&model.Board{}).Select("category, COUNT(*) AS cnt").Group("category").Scan(&rows).Error
	cntMap := make(map[string]int64, len(rows))
	for _, r := range rows {
		cntMap[r.Category] = r.Cnt
	}
	for i := range cats {
		cats[i].BoardsCount = cntMap[cats[i].Code]
	}
	return cats
}

// SaveBoardCategory 新增或更新版块分类，更新名称时在事务中同步下属版块的分组名称并记录审计日志。
func (s *AdminService) SaveBoardCategory(ctx context.Context, operator *model.User, id uint64, code, name string, showOnHome bool, sortOrder int, isActive bool, ip string) error {
	code = strings.TrimSpace(strings.ToLower(code))
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%w: 分类名称不能为空", ErrInvalidInput)
	}
	now := time.Now()
	if id == 0 {
		if code == "" {
			return fmt.Errorf("%w: 分类标识编码不能为空", ErrInvalidInput)
		}
		if code == "all" || code == "digest" || code == "hot" || code == "following" {
			return fmt.Errorf("%w: 分类编码不能使用系统保留词 (all/digest/hot/following)", ErrInvalidInput)
		}
		cat := model.BoardCategory{
			Code:       code,
			Name:       name,
			ShowOnHome: showOnHome,
			SortOrder:  sortOrder,
			IsActive:   isActive,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := s.db.WithContext(ctx).Create(&cat).Error; err != nil {
			return fmt.Errorf("%w: 分类编码已存在或保存失败", ErrConflict)
		}
		s.rbac.RecordAuditLog(ctx, operator, PermAdminBoardsManage, "board_category.create", "board_category", &cat.ID,
			fmt.Sprintf("新增版块分类「%s」(%s)", cat.Name, cat.Code), ip)
		return nil
	}

	var existing model.BoardCategory
	if err := s.db.WithContext(ctx).First(&existing, id).Error; err != nil {
		return ErrNotFound
	}
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.BoardCategory{}).Where("id = ?", id).Updates(map[string]any{
			"name":         name,
			"show_on_home": showOnHome,
			"sort_order":   sortOrder,
			"is_active":    isActive,
			"updated_at":   now,
		}).Error; err != nil {
			return err
		}
		// Keep boards.group_name synced with updated category name
		if existing.Name != name {
			_ = tx.Model(&model.Board{}).Where("category = ?", existing.Code).Update("group_name", name).Error
		}
		return nil
	}); err != nil {
		return err
	}
	s.rbac.RecordAuditLog(ctx, operator, PermAdminBoardsManage, "board_category.update", "board_category", &id,
		fmt.Sprintf("更新版块分类「%s」(首页Tab:%v 排序:%d 启用:%v)", name, showOnHome, sortOrder, isActive), ip)
	return nil
}

// DeleteBoardCategory 校验分类下无关联版块后删除版块分类并记录审计日志。
func (s *AdminService) DeleteBoardCategory(ctx context.Context, operator *model.User, id uint64, ip string) error {
	var cat model.BoardCategory
	if err := s.db.WithContext(ctx).First(&cat, id).Error; err != nil {
		return ErrNotFound
	}
	var cnt int64
	_ = s.db.WithContext(ctx).Model(&model.Board{}).Where("category = ?", cat.Code).Count(&cnt).Error
	if cnt > 0 {
		return fmt.Errorf("%w: 该分类下仍有 %d 个版块，请先调整版块分类后再删除", ErrConflict, cnt)
	}
	if err := s.db.WithContext(ctx).Delete(&cat).Error; err != nil {
		return err
	}
	s.rbac.RecordAuditLog(ctx, operator, PermAdminBoardsManage, "board_category.delete", "board_category", &id,
		fmt.Sprintf("删除版块分类「%s」(%s)", cat.Name, cat.Code), ip)
	return nil
}

// ListAllBoards 按排序权重和 ID 升序查询所有版块列表。
func (s *AdminService) ListAllBoards(ctx context.Context) []model.Board {
	var boards []model.Board
	_ = s.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&boards).Error
	return boards
}

// SaveBoard 新增或更新版块信息（含默认图标、色调与分组名称填充）并记录审计日志。
func (s *AdminService) SaveBoard(ctx context.Context, operator *model.User, id uint64, slug, groupName, category, name, desc, notice, icon, tone string, sortOrder int, isHidden bool, ip string) error {
	slug = strings.TrimSpace(slug)
	name = strings.TrimSpace(name)
	category = strings.TrimSpace(category)
	groupName = strings.TrimSpace(groupName)
	if slug == "" || name == "" {
		return fmt.Errorf("%w: 版块 slug 与名称不能为空", ErrInvalidInput)
	}
	if category != "" && groupName == "" {
		var cat model.BoardCategory
		if err := s.db.WithContext(ctx).Where("code = ?", category).First(&cat).Error; err == nil {
			groupName = cat.Name
		}
	}
	if groupName == "" {
		groupName = "默认分区"
	}
	now := time.Now()
	if id == 0 {
		b := model.Board{
			Slug:        slug,
			GroupName:   strings.TrimSpace(groupName),
			Category:    strings.TrimSpace(category),
			Name:        name,
			Description: strings.TrimSpace(desc),
			Notice:      strings.TrimSpace(notice),
			Icon:        strings.TrimSpace(icon),
			Tone:        strings.TrimSpace(tone),
			SortOrder:   sortOrder,
			IsHidden:    isHidden,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if b.Icon == "" {
			b.Icon = "bi-chat-square-text"
		}
		if b.Tone == "" {
			b.Tone = "node-blue"
		}
		if err := s.db.WithContext(ctx).Create(&b).Error; err != nil {
			return err
		}
		s.rbac.RecordAuditLog(ctx, operator, PermAdminBoardsManage, "board.create", "board", &b.ID,
			fmt.Sprintf("新增版块「%s」(%s)", b.Name, b.Slug), ip)
		return nil
	}

	updates := map[string]any{
		"name":        name,
		"description": strings.TrimSpace(desc),
		"notice":      strings.TrimSpace(notice),
		"sort_order":  sortOrder,
		"is_hidden":   isHidden,
		"updated_at":  now,
	}
	if strings.TrimSpace(groupName) != "" {
		updates["group_name"] = strings.TrimSpace(groupName)
	}
	if strings.TrimSpace(category) != "" {
		updates["category"] = strings.TrimSpace(category)
	}
	if strings.TrimSpace(icon) != "" {
		updates["icon"] = strings.TrimSpace(icon)
	}
	if strings.TrimSpace(tone) != "" {
		updates["tone"] = strings.TrimSpace(tone)
	}
	if err := s.db.WithContext(ctx).Model(&model.Board{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return err
	}
	s.rbac.RecordAuditLog(ctx, operator, PermAdminBoardsManage, "board.update", "board", &id,
		fmt.Sprintf("编辑版块「%s」(图标:%s 排序:%d 隐藏:%v)", name, icon, sortOrder, isHidden), ip)
	return nil
}

// DeleteBoard 校验版块下无有效主题后，在事务中清理版块关注关系、删除版块并刷新统计缓存。
func (s *AdminService) DeleteBoard(ctx context.Context, operator *model.User, id uint64, ip string) error {
	var b model.Board
	if err := s.db.WithContext(ctx).First(&b, id).Error; err != nil {
		return ErrNotFound
	}
	var activeThreads int64
	if err := s.db.WithContext(ctx).Model(&model.Thread{}).
		Where("board_id = ? AND deleted_at IS NULL", id).Count(&activeThreads).Error; err != nil {
		return err
	}
	if activeThreads > 0 {
		return fmt.Errorf("%w: 该版块下仍有 %d 篇主题，请先转移或删除主题后再删除版块", ErrConflict, activeThreads)
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("board_id = ?", id).Delete(&model.BoardFollow{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Board{}, id).Error
	})
	if err != nil {
		return err
	}
	_ = s.rdb.Del(ctx, "kubbs:cache:stats").Err()
	s.rbac.RecordAuditLog(ctx, operator, PermAdminBoardsManage, "board.delete", "board", &id,
		fmt.Sprintf("删除版块「%s」(%s)", b.Name, b.Slug), ip)
	return nil
}

// ListAllAds 查询所有广告位配置列表。
func (s *AdminService) ListAllAds(ctx context.Context) []model.AdSlot {
	var ads []model.AdSlot
	_ = s.db.WithContext(ctx).Order("id ASC").Find(&ads).Error
	return ads
}

// SaveAd 新增或更新广告位配置并记录审计日志。
func (s *AdminService) SaveAd(ctx context.Context, operator *model.User, id uint64, slotKey, variant, tag, title, desc, cta, targetURL string, isActive bool, ip string) error {
	title = strings.TrimSpace(title)
	if title == "" || strings.TrimSpace(slotKey) == "" {
		return fmt.Errorf("%w: 广告位标识与标题不能为空", ErrInvalidInput)
	}
	now := time.Now()
	if id == 0 {
		ad := model.AdSlot{
			SlotKey:     strings.TrimSpace(slotKey),
			Variant:     strings.TrimSpace(variant),
			Tag:         strings.TrimSpace(tag),
			Title:       title,
			Description: strings.TrimSpace(desc),
			CTAText:     strings.TrimSpace(cta),
			TargetURL:   strings.TrimSpace(targetURL),
			IsActive:    isActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := s.db.WithContext(ctx).Create(&ad).Error; err != nil {
			return err
		}
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "ad.create", "ad", &ad.ID,
			fmt.Sprintf("新增广告位 [%s] %s", ad.SlotKey, ad.Title), ip)
		return nil
	}

	if err := s.db.WithContext(ctx).Model(&model.AdSlot{}).Where("id = ?", id).Updates(map[string]any{
		"title":       title,
		"description": strings.TrimSpace(desc),
		"cta_text":    strings.TrimSpace(cta),
		"target_url":  strings.TrimSpace(targetURL),
		"is_active":   isActive,
		"updated_at":  now,
	}).Error; err != nil {
		return err
	}
	s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "ad.update", "ad", &id,
		fmt.Sprintf("更新广告位 [%s] %s (启用:%v)", slotKey, title, isActive), ip)
	return nil
}

// ListAllMedals 按排序权重和 ID 升序查询所有社区勋章配置。
func (s *AdminService) ListAllMedals(ctx context.Context) []model.Medal {
	var list []model.Medal
	_ = s.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&list).Error
	return list
}

// SaveMedal 新增或更新社区勋章配置并记录审计日志。
func (s *AdminService) SaveMedal(ctx context.Context, operator *model.User, id uint64, code, name, icon, tone string, price uint, desc string, sortOrder int, isActive bool, ip string) error {
	name = strings.TrimSpace(name)
	code = strings.TrimSpace(code)
	if name == "" {
		return fmt.Errorf("%w: 勋章名称不能为空", ErrInvalidInput)
	}
	now := time.Now()
	if id == 0 {
		if code == "" {
			return fmt.Errorf("%w: 新增勋章必须填写唯一编码", ErrInvalidInput)
		}
		if icon == "" {
			icon = "bi-award-fill"
		}
		if tone == "" {
			tone = "medal-gold"
		}
		m := model.Medal{
			Code:        code,
			Name:        name,
			Icon:        strings.TrimSpace(icon),
			Tone:        strings.TrimSpace(tone),
			Price:       price,
			Description: strings.TrimSpace(desc),
			SortOrder:   sortOrder,
			IsActive:    isActive,
			CreatedAt:   now,
		}
		if err := s.db.WithContext(ctx).Create(&m).Error; err != nil {
			return err
		}
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "medal.create", "medal", &m.ID,
			fmt.Sprintf("新增社区勋章「%s」(价格:%d 铜币)", m.Name, m.Price), ip)
		return nil
	}

	updates := map[string]any{
		"name":        name,
		"price":       price,
		"description": strings.TrimSpace(desc),
		"sort_order":  sortOrder,
		"is_active":   isActive,
	}
	if strings.TrimSpace(icon) != "" {
		updates["icon"] = strings.TrimSpace(icon)
	}
	if strings.TrimSpace(tone) != "" {
		updates["tone"] = strings.TrimSpace(tone)
	}
	if err := s.db.WithContext(ctx).Model(&model.Medal{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return err
	}
	s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "medal.update", "medal", &id,
		fmt.Sprintf("更新社区勋章「%s」(价格:%d 上架:%v)", name, price, isActive), ip)
	return nil
}

// ListAllShopItems 按排序权重和 ID 升序查询所有商城道具配置。
func (s *AdminService) ListAllShopItems(ctx context.Context) []model.ShopItem {
	var list []model.ShopItem
	_ = s.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&list).Error
	return list
}

// SaveShopItem 校验扩展 JSON 配置合法性后更新商城道具信息并记录审计日志。
func (s *AdminService) SaveShopItem(ctx context.Context, operator *model.User, id uint64, name, icon, tone string, price uint, desc, configStr string, sortOrder int, isActive bool, ip string) error {
	name = strings.TrimSpace(name)
	if name == "" || id == 0 {
		return fmt.Errorf("%w: 道具ID与名称不能为空", ErrInvalidInput)
	}
	configStr = strings.TrimSpace(configStr)
	if configStr == "" {
		configStr = "{}"
	}
	var js map[string]any
	if err := json.Unmarshal([]byte(configStr), &js); err != nil {
		return fmt.Errorf("%w: 扩展配置必须是合法 JSON 格式", ErrInvalidInput)
	}

	now := time.Now()
	updates := map[string]any{
		"name":        name,
		"price":       price,
		"description": strings.TrimSpace(desc),
		"config_json": json.RawMessage(configStr),
		"sort_order":  sortOrder,
		"is_active":   isActive,
		"updated_at":  now,
	}
	if strings.TrimSpace(icon) != "" {
		updates["icon"] = strings.TrimSpace(icon)
	}
	if strings.TrimSpace(tone) != "" {
		updates["tone"] = strings.TrimSpace(tone)
	}
	if err := s.db.WithContext(ctx).Model(&model.ShopItem{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return err
	}
	s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "shop_item.update", "shop_item", &id,
		fmt.Sprintf("更新商城道具「%s」(价格:%d 上架:%v 配置:%s)", name, price, isActive, configStr), ip)
	return nil
}

// ListAnnouncements 查询最近发布的最多 50 条全站系统公告。
func (s *AdminService) ListAnnouncements(ctx context.Context) []model.SystemAnnouncement {
	var list []model.SystemAnnouncement
	_ = s.db.WithContext(ctx).Order("id DESC").Limit(50).Find(&list).Error
	return list
}

// SendSystemMessage 发送定向用户系统通知或全站广播公告，并刷新对应未读缓存或全局公告版本号。
func (s *AdminService) SendSystemMessage(ctx context.Context, operator *model.User, scope, targetUsername, title, content, link, ip string) error {
	title = strings.TrimSpace(title)
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	content = strings.TrimSpace(content)
	link = strings.TrimSpace(link)
	if title == "" {
		return fmt.Errorf("%w: 系统消息标题不能为空", ErrInvalidInput)
	}
	if len([]rune(title)) > 160 {
		return fmt.Errorf("%w: 系统消息标题不能超过 160 字", ErrInvalidInput)
	}
	if len([]rune(content)) > 500 {
		return fmt.Errorf("%w: 系统消息正文不能超过 500 字", ErrInvalidInput)
	}
	if link == "/" {
		link = ""
	}
	if link != "" && (!strings.HasPrefix(link, "/") || strings.HasPrefix(link, "//")) {
		return fmt.Errorf("%w: 跳转链接必须是站内路径（以 / 开头）", ErrInvalidInput)
	}

	now := time.Now()
	if scope == "user" {
		targetUsername = strings.TrimSpace(targetUsername)
		var target model.User
		if err := s.db.WithContext(ctx).Where("username = ?", targetUsername).First(&target).Error; err != nil {
			return fmt.Errorf("%w: 未找到目标用户「%s」", ErrNotFound, targetUsername)
		}
		n := model.Notification{
			UserID:    target.ID,
			ActorID:   &operator.ID,
			Type:      "system",
			Title:     title,
			Content:   content,
			Link:      link,
			IsRead:    false,
			CreatedAt: now,
		}
		if err := s.db.WithContext(ctx).Create(&n).Error; err != nil {
			return err
		}
		invalidateUnreadCache(ctx, s.rdb, target.ID)

		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "system_msg.user", "user", &target.ID,
			fmt.Sprintf("向用户「%s」发送定向系统消息：%s", target.Username, title), ip)
		return nil
	}

	// Default: global broadcast (write 1 row, read-time merge)
	ann := model.SystemAnnouncement{
		Title:      title,
		Content:    content,
		Link:       link,
		SenderID:   operator.ID,
		SenderName: operator.Username,
		IsActive:   true,
		CreatedAt:  now,
	}
	if err := s.db.WithContext(ctx).Create(&ann).Error; err != nil {
		return err
	}
	// Bump global version in O(1) so all users' unread badges refresh immediately
	_ = s.rdb.Incr(ctx, "kubbs:ann:ver").Err()

	s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "system_msg.broadcast", "announcement", &ann.ID,
		fmt.Sprintf("发送全站广播系统消息：%s", title), ip)
	return nil
}

// WithdrawAnnouncement 撤回指定的全站系统公告，递增全局公告版本号并记录审计日志。
func (s *AdminService) WithdrawAnnouncement(ctx context.Context, operator *model.User, id uint64, ip string) error {
	var ann model.SystemAnnouncement
	if err := s.db.WithContext(ctx).First(&ann, id).Error; err != nil {
		return ErrNotFound
	}
	if err := s.db.WithContext(ctx).Model(&model.SystemAnnouncement{}).Where("id = ?", id).Update("is_active", false).Error; err != nil {
		return err
	}
	_ = s.rdb.Incr(ctx, "kubbs:ann:ver").Err()
	s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "system_msg.withdraw", "announcement", &id,
		fmt.Sprintf("撤回全站系统消息：%s", ann.Title), ip)
	return nil
}
