package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"kubbsv2/internal/model"
)

type AdminService struct {
	db      *gorm.DB
	rdb     *redis.Client
	rbac    *RBACService
	siteSvc *SiteService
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
	TotalUsers         int64
	TodayUsers         int64
	MutedOrBannedUsers int64
	TotalThreads       int64
	TodayThreads       int64
	TotalReplies       int64
	TodayReplies       int64
	PendingReports     int64
	RecycleCount       int64
	ActiveAds          int64
	AuditCount         int64
	WeekThreads        int64
	WeekReplies        int64
	WeekUsers          int64
	Trends             []DailyTrendPoint
	RecentLogs         []model.AuditLog
}

// NewAdminService 创建并返回后台管理服务实例。
func NewAdminService(db *gorm.DB, rdb *redis.Client, rbac *RBACService, siteSvc *SiteService) *AdminService {
	return &AdminService{db: db, rdb: rdb, rbac: rbac, siteSvc: siteSvc}
}

// GetDashboard 汇总后台仪表盘的核心统计指标、待办计数、近 7 日趋势数据及最近审计日志。
func (s *AdminService) GetDashboard(ctx context.Context) AdminDashboardData {
	var d AdminDashboardData
	todayStart := startOfLocalDay(time.Now())
	_ = s.db.WithContext(ctx).Model(&model.User{}).Count(&d.TotalUsers).Error
	_ = s.db.WithContext(ctx).Model(&model.User{}).Where("created_at >= ?", todayStart).Count(&d.TodayUsers).Error
	_ = s.db.WithContext(ctx).Model(&model.User{}).Where("status IN ?", []int8{model.UserStatusMuted, model.UserStatusBanned}).Count(&d.MutedOrBannedUsers).Error
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).Where("deleted_at IS NULL").Count(&d.TotalThreads).Error
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).Where("deleted_at IS NULL AND created_at >= ?", todayStart).Count(&d.TodayThreads).Error
	_ = s.db.WithContext(ctx).Model(&model.Reply{}).Where("deleted_at IS NULL").Count(&d.TotalReplies).Error
	_ = s.db.WithContext(ctx).Model(&model.Reply{}).Where("deleted_at IS NULL AND created_at >= ?", todayStart).Count(&d.TodayReplies).Error
	_ = s.db.WithContext(ctx).Model(&model.Report{}).Where("status = 0").Count(&d.PendingReports).Error
	var delThreads, delReplies int64
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).Where("deleted_at IS NOT NULL").Count(&delThreads).Error
	_ = s.db.WithContext(ctx).Model(&model.Reply{}).Where("deleted_at IS NOT NULL").Count(&delReplies).Error
	d.RecycleCount = delThreads + delReplies
	_ = s.db.WithContext(ctx).Model(&model.AdSlot{}).Where("is_active = 1").Count(&d.ActiveAds).Error
	_ = s.db.WithContext(ctx).Model(&model.AuditLog{}).Count(&d.AuditCount).Error
	d.Trends = s.build7DayTrends(ctx, todayStart)
	for _, pt := range d.Trends {
		d.WeekThreads += pt.Threads
		d.WeekReplies += pt.Replies
		d.WeekUsers += pt.Users
	}
	d.RecentLogs = s.rbac.ListAuditLogs(ctx, "", 8)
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
	_ = s.db.WithContext(ctx).Omit("ContentMD", "ContentHTML").Preload("Board").Preload("Author").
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
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ? AND deleted_at IS NOT NULL", id).First(&t).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrNotFound
				}
				return err
			}
			if action == "restore" {
				boardUpdate := tx.Model(&model.Board{}).Where("id = ?", t.BoardID).
					UpdateColumn("topics_count", gorm.Expr("topics_count + 1"))
				if boardUpdate.Error != nil {
					return boardUpdate.Error
				}
				if boardUpdate.RowsAffected == 0 {
					return fmt.Errorf("%w: 原版块已删除，无法恢复该主题", ErrConflict)
				}
				return tx.Model(&model.Thread{}).Where("id = ?", t.ID).Updates(map[string]any{
					"deleted_at": nil,
					"updated_at": now,
				}).Error
			}
			// 彻底清除
			return purgeThreadTx(tx, t.ID)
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
		if err := tx.Where("reply_id = ?", r.ID).Delete(&model.ReplyLike{}).Error; err != nil {
			return err
		}
		return tx.Delete(&r).Error
	})
	if err != nil {
		return err
	}
	invalidateForumMetaCaches(ctx, s.rdb)
	s.rbac.RecordAuditLog(ctx, operator, PermAdminThreadsManage, "recycle."+targetType+"."+action, targetType, &id,
		fmt.Sprintf("回收站执行 %s (%s #%d)", action, targetType, id), ip)
	return nil
}

// AdminUserCounts 汇总后台用户筛选各维度的数量统计。
type AdminUserCounts struct {
	Total  int64
	Normal int64
	Muted  int64
	Banned int64
	Staff  int64
}

// ListUsersPage 支持按状态/团队维度、关键字与分页查询用户列表，并返回各状态汇总计数。
func (s *AdminService) ListUsersPage(ctx context.Context, keyword, statusFilter string, page, pageSize int) ([]model.User, int64, AdminUserCounts) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > model.MaxListPageSize {
		pageSize = 20
	}

	var counts AdminUserCounts
	_ = s.db.WithContext(ctx).Model(&model.User{}).Count(&counts.Total).Error
	_ = s.db.WithContext(ctx).Model(&model.User{}).Where("status = ?", model.UserStatusNormal).Count(&counts.Normal).Error
	_ = s.db.WithContext(ctx).Model(&model.User{}).Where("status = ?", model.UserStatusMuted).Count(&counts.Muted).Error
	_ = s.db.WithContext(ctx).Model(&model.User{}).Where("status = ?", model.UserStatusBanned).Count(&counts.Banned).Error
	_ = s.db.WithContext(ctx).Model(&model.User{}).
		Where("is_admin = 1 OR id IN (SELECT user_id FROM user_roles) OR id IN (SELECT user_id FROM board_moderators)").
		Count(&counts.Staff).Error

	q := s.db.WithContext(ctx).Model(&model.User{})
	switch statusFilter {
	case "normal":
		q = q.Where("status = ?", model.UserStatusNormal)
	case "muted":
		q = q.Where("status = ?", model.UserStatusMuted)
	case "banned":
		q = q.Where("status = ?", model.UserStatusBanned)
	case "staff":
		q = q.Where("is_admin = 1 OR id IN (SELECT user_id FROM user_roles) OR id IN (SELECT user_id FROM board_moderators)")
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + escapeLikeKeyword(kw) + "%"
		q = q.Where("username LIKE ? OR email LIKE ? OR role_title LIKE ?", like, like, like)
	}

	var total int64
	_ = q.Count(&total).Error
	var users []model.User
	_ = q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&users).Error
	return users, total, counts
}

// userForAccountChange 锁定目标账号并用数据库中的权限确认操作范围。
func userForAccountChange(tx *gorm.DB, operator *model.User, targetID uint64) (*model.User, error) {
	var target model.User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&target, targetID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if operator.IsAdmin {
		return &target, nil
	}
	if target.IsAdmin {
		return nil, fmt.Errorf("%w: 仅超级管理员可管理超级管理员账号", ErrForbidden)
	}
	targetPerms, err := loadUserPermissionCodes(tx, targetID)
	if err != nil {
		return nil, err
	}
	operatorPerms, err := loadUserPermissionCodes(tx, operator.ID)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(operatorPerms, PermAdminUsersManage) {
		return nil, ErrForbidden
	}
	for _, code := range targetPerms {
		if !slices.Contains(operatorPerms, code) {
			return nil, fmt.Errorf("%w: 无权管理拥有更高后台权限的账号", ErrForbidden)
		}
	}
	return &target, nil
}

// UpdateUserStatus 修改指定用户的账号状态（正常/禁言/封禁），禁止修改自身状态并记录审计日志。
func (s *AdminService) UpdateUserStatus(ctx context.Context, operator *model.User, targetID uint64, status int8, ip string) error {
	if status < 1 || status > 3 {
		return ErrInvalidInput
	}
	if operator == nil {
		return ErrForbidden
	}
	if operator.ID == targetID {
		return fmt.Errorf("%w: 不能修改自己的账号状态", ErrInvalidInput)
	}
	var username string
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		target, err := userForAccountChange(tx, operator, targetID)
		if err != nil {
			return err
		}
		username = target.Username
		return tx.Model(target).Updates(map[string]any{
			"status":     status,
			"updated_at": time.Now(),
		}).Error
	}); err != nil {
		return err
	}
	if status == model.UserStatusBanned {
		revokeUserSessions(ctx, s.rdb, targetID)
		s.rbac.InvalidateUserPerms(ctx, targetID)
	}
	labels := map[int8]string{model.UserStatusNormal: "正常", model.UserStatusMuted: "禁言", model.UserStatusBanned: "封禁"}
	s.rbac.RecordAuditLog(ctx, operator, PermAdminUsersManage, "user.status", "user", &targetID,
		fmt.Sprintf("将用户「%s」状态修改为：%s", username, labels[status]), ip)
	return nil
}

// ResetUserPassword 由管理员直接重置指定用户的登录密码，吊销该用户已有会话并写入审计日志。
func (s *AdminService) ResetUserPassword(ctx context.Context, operator *model.User, targetID uint64, newPassword, ip string) error {
	if operator == nil {
		return ErrForbidden
	}
	if len(newPassword) < model.PasswordMinLen {
		return fmt.Errorf("%w: 新密码长度不能少于 %d 位", ErrInvalidInput, model.PasswordMinLen)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	var username string
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		target, err := userForAccountChange(tx, operator, targetID)
		if err != nil {
			return err
		}
		username = target.Username
		return tx.Model(target).Updates(map[string]any{
			"password_hash": string(hash),
			"updated_at":    time.Now(),
		}).Error
	}); err != nil {
		return err
	}
	if operator.ID != targetID {
		revokeUserSessions(ctx, s.rdb, targetID)
	}
	s.rbac.RecordAuditLog(ctx, operator, PermAdminUsersManage, "user.reset_password", "user", &targetID,
		fmt.Sprintf("管理员重置了用户「%s」的登录密码并吊销历史会话", username), ip)
	return nil
}

// UpdateUsername 由管理员修改指定用户的用户名，校验长度与唯一性并写入审计日志。
func (s *AdminService) UpdateUsername(ctx context.Context, operator *model.User, targetID uint64, newUsername, ip string) error {
	newUsername = strings.TrimSpace(newUsername)
	runeLen := len([]rune(newUsername))
	if runeLen < model.UsernameMinRunes || runeLen > model.UsernameMaxRunes {
		return fmt.Errorf("%w: 用户名需 %d~%d 字", ErrInvalidInput, model.UsernameMinRunes, model.UsernameMaxRunes)
	}
	var target model.User
	if err := s.db.WithContext(ctx).First(&target, targetID).Error; err != nil {
		return ErrNotFound
	}
	if target.IsAdmin && (operator == nil || !operator.IsAdmin) {
		return fmt.Errorf("%w: 仅超级管理员可修改超级管理员用户名", ErrForbidden)
	}
	if target.Username == newUsername {
		return fmt.Errorf("%w: 新用户名与当前用户名相同", ErrInvalidInput)
	}
	var exists int64
	if err := s.db.WithContext(ctx).Model(&model.User{}).
		Where("username = ? AND id <> ?", newUsername, targetID).Count(&exists).Error; err != nil {
		return err
	}
	if exists > 0 {
		return fmt.Errorf("%w: 该用户名已被其他成员占用", ErrConflict)
	}
	if err := s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", targetID).Updates(map[string]any{
		"username":   newUsername,
		"updated_at": time.Now(),
	}).Error; err != nil {
		return err
	}
	s.rbac.RecordAuditLog(ctx, operator, PermAdminUsersManage, "user.username", "user", &targetID,
		fmt.Sprintf("将用户 #%d 的用户名由「%s」修改为「%s」", targetID, target.Username, newUsername), ip)
	return nil
}

// AdjustUserCoins 在事务中调整指定用户的酷币余额（单次范围 -10000 ~ +10000）并记录审计日志。
func (s *AdminService) AdjustUserCoins(ctx context.Context, operator *model.User, targetID uint64, delta int, reason, ip string) (uint, error) {
	if delta == 0 || delta > model.MaxAdminCoinDelta || delta < -model.MaxAdminCoinDelta {
		return 0, fmt.Errorf("%w: 单次酷币调整范围为 -%d ~ +%d", ErrInvalidInput, model.MaxAdminCoinDelta, model.MaxAdminCoinDelta)
	}
	var target model.User
	if err := s.db.WithContext(ctx).First(&target, targetID).Error; err != nil {
		return 0, ErrNotFound
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "管理员后台调整酷币"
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
		fmt.Sprintf("调整用户「%s」酷币 %+d（原因：%s），余额 %d", target.Username, delta, reason, balance), ip)
	return balance, nil
}

// AdminThreadFilter 定义管理后台主题列表的多维筛选与分页参数。
type AdminThreadFilter struct {
	Keyword  string
	BoardID  uint64
	State    string // 筛选类型：all（全部）| pinned（置顶）| digest（精华）| locked（锁定）| bounty（悬赏）
	Page     int
	PageSize int
}

// ListThreadsPage 按版块、属性状态与标题/作者关键词分页查询主题列表。
func (s *AdminService) ListThreadsPage(ctx context.Context, f AdminThreadFilter) ([]model.Thread, int64) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize <= 0 || f.PageSize > model.MaxListPageSize {
		f.PageSize = 20
	}
	q := s.db.WithContext(ctx).Model(&model.Thread{}).Where("threads.deleted_at IS NULL")
	if f.BoardID > 0 {
		q = q.Where("threads.board_id = ?", f.BoardID)
	}
	switch f.State {
	case "pinned":
		q = q.Where("threads.is_pinned = 1")
	case "digest":
		q = q.Where("threads.is_digest = 1")
	case "locked":
		q = q.Where("threads.is_locked = 1")
	case "bounty":
		q = q.Where("threads.bounty_coins > 0")
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + escapeLikeKeyword(kw) + "%"
		q = q.Joins("LEFT JOIN users u_adm ON u_adm.id = threads.user_id").
			Where("threads.title LIKE ? OR u_adm.username LIKE ?", like, like)
	}

	var total int64
	_ = q.Count(&total).Error

	var threads []model.Thread
	_ = q.Omit("ContentMD", "ContentHTML").
		Preload("Board").
		Preload("Author").
		Order("threads.is_pinned DESC, threads.id DESC").
		Offset((f.Page - 1) * f.PageSize).
		Limit(f.PageSize).
		Find(&threads).Error
	return threads, total
}

// ModerateThread 执行主题管理操作（置顶/精华/锁定/移动版块/软删除），加精时首次奖励作者威望并记录审计日志。
func (s *AdminService) ModerateThread(ctx context.Context, operator *model.User, threadID uint64, action, targetBoardSlug, ip string) error {
	var t model.Thread
	if err := s.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", threadID).First(&t).Error; err != nil {
		return ErrNotFound
	}
	_, err := executeThreadModeration(ctx, s.db, s.rdb, s.siteSvc, s.rbac, operator, &t, PermAdminThreadsManage, action, targetBoardSlug, ip)
	return err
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
		// 同步更新版块表的 group_name 字段，保持与分类名称一致
		if existing.Name != name {
			if err := tx.Model(&model.Board{}).Where("category = ?", existing.Code).Update("group_name", name).Error; err != nil {
				return err
			}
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

// ListAllBoards 按排序权重和 ID 升序查询所有版块列表并附带各版块版主名单。
func (s *AdminService) ListAllBoards(ctx context.Context) []model.Board {
	var boards []model.Board
	_ = s.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&boards).Error
	attachBoardModerators(ctx, s.db, boards)
	return boards
}

// SaveBoardInput 封装新增或编辑版块的基础属性、版主名单与发帖互动权限参数。
type SaveBoardInput struct {
	ID           uint64  `json:"id"`
	Slug         string  `json:"slug"`
	GroupName    string  `json:"group_name"`
	Category     string  `json:"category"`
	Name         string  `json:"name" binding:"required"`
	Description  string  `json:"description"`
	Notice       string  `json:"notice"`
	Icon         string  `json:"icon"`
	Tone         string  `json:"tone"`
	SortOrder    int     `json:"sort_order"`
	IsHidden     bool    `json:"is_hidden"`
	PostPerm     string  `json:"post_perm"`
	MinPostLevel int     `json:"min_post_level"`
	MinPostDays  int     `json:"min_post_days"`
	AllowReply   *bool   `json:"allow_reply"`
	Moderators   *string `json:"moderators"`
}

var boardIconPattern = regexp.MustCompile(`^bi-[a-z0-9]+(-[a-z0-9]+)*$`)

// SaveBoard 新增或更新版块信息（含准入规则、默认样式与版主名单同步）并记录审计日志。
func (s *AdminService) SaveBoard(ctx context.Context, operator *model.User, in SaveBoardInput, ip string) error {
	slug := strings.TrimSpace(in.Slug)
	name := strings.TrimSpace(in.Name)
	category := strings.TrimSpace(in.Category)
	groupName := strings.TrimSpace(in.GroupName)
	icon := strings.TrimSpace(in.Icon)
	if (in.ID == 0 && slug == "") || name == "" {
		return fmt.Errorf("%w: 版块 slug 与名称不能为空", ErrInvalidInput)
	}
	if icon != "" && (len(icon) > 64 || !boardIconPattern.MatchString(icon)) {
		return fmt.Errorf("%w: 版块图标必须是有效的 Bootstrap Icons 类名", ErrInvalidInput)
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

	postPerm := model.NormalizeBoardPostPerm(in.PostPerm)
	minLv := model.NormalizeBoardMinLevel(in.MinPostLevel)
	minDays := model.NormalizeBoardMinDays(in.MinPostDays)
	allowReply := true
	if in.AllowReply != nil {
		allowReply = *in.AllowReply
	}

	var modInput []string
	if in.Moderators != nil {
		modInput = parseModeratorUsernames(*in.Moderators)
	}
	now := time.Now()
	if in.ID == 0 {
		b := model.Board{
			Slug:         slug,
			GroupName:    strings.TrimSpace(groupName),
			Category:     strings.TrimSpace(category),
			Name:         name,
			Description:  strings.TrimSpace(in.Description),
			Notice:       strings.TrimSpace(in.Notice),
			Icon:         icon,
			Tone:         strings.TrimSpace(in.Tone),
			SortOrder:    in.SortOrder,
			IsHidden:     in.IsHidden,
			PostPerm:     postPerm,
			MinPostLevel: minLv,
			MinPostDays:  minDays,
			AllowReply:   allowReply,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if b.Icon == "" {
			b.Icon = "bi-chat-square-text"
		}
		if b.Tone == "" {
			b.Tone = "node-blue"
		}
		var resolvedMods []string
		if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&b).Error; err != nil {
				return err
			}
			if !allowReply {
				// GORM Create 会对 false 应用字段默认值，显式写入用户设置。
				if err := tx.Model(&b).UpdateColumn("allow_reply", false).Error; err != nil {
					return err
				}
				b.AllowReply = false
			}
			if in.Moderators != nil {
				var txErr error
				resolvedMods, txErr = replaceBoardModeratorsTx(tx, b.ID, modInput, now)
				return txErr
			}
			return nil
		}); err != nil {
			return err
		}
		s.rbac.RecordAuditLog(ctx, operator, PermAdminBoardsManage, "board.create", "board", &b.ID,
			fmt.Sprintf("新增版块「%s」(%s) 权限:%s 回帖:%v 版主:[%s]", b.Name, b.Slug, b.PostRuleSummary(), b.AllowReply, strings.Join(resolvedMods, ",")), ip)
		return nil
	}

	updates := map[string]any{
		"name":           name,
		"description":    strings.TrimSpace(in.Description),
		"notice":         strings.TrimSpace(in.Notice),
		"sort_order":     in.SortOrder,
		"is_hidden":      in.IsHidden,
		"post_perm":      postPerm,
		"min_post_level": minLv,
		"min_post_days":  minDays,
		"allow_reply":    allowReply,
		"updated_at":     now,
	}
	if strings.TrimSpace(groupName) != "" {
		updates["group_name"] = strings.TrimSpace(groupName)
	}
	if strings.TrimSpace(category) != "" {
		updates["category"] = strings.TrimSpace(category)
	}
	if icon != "" {
		updates["icon"] = icon
	}
	if strings.TrimSpace(in.Tone) != "" {
		updates["tone"] = strings.TrimSpace(in.Tone)
	}
	var resolvedMods []string
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Board{}).Where("id = ?", in.ID).Updates(updates).Error; err != nil {
			return err
		}
		if in.Moderators != nil {
			var txErr error
			resolvedMods, txErr = replaceBoardModeratorsTx(tx, in.ID, modInput, now)
			return txErr
		}
		return nil
	}); err != nil {
		return err
	}
	modNote := ""
	if in.Moderators != nil {
		modNote = fmt.Sprintf(" 版主:[%s]", strings.Join(resolvedMods, ","))
	}
	rulePreview := (model.Board{PostPerm: postPerm, MinPostLevel: minLv, MinPostDays: minDays}).PostRuleSummary()
	s.rbac.RecordAuditLog(ctx, operator, PermAdminBoardsManage, "board.update", "board", &in.ID,
		fmt.Sprintf("编辑版块「%s」(权限:%s 回帖:%v 排序:%d 隐藏:%v)%s", name, rulePreview, allowReply, in.SortOrder, in.IsHidden, modNote), ip)
	return nil
}

// SetBoardModerators 单独设置指定版块的版主用户名列表并写入审计日志。
func (s *AdminService) SetBoardModerators(ctx context.Context, operator *model.User, boardID uint64, rawUsernames, ip string) ([]string, error) {
	var b model.Board
	if err := s.db.WithContext(ctx).First(&b, boardID).Error; err != nil {
		return nil, ErrNotFound
	}
	modInput := parseModeratorUsernames(rawUsernames)
	var resolved []string
	now := time.Now()
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		resolved, txErr = replaceBoardModeratorsTx(tx, boardID, modInput, now)
		return txErr
	}); err != nil {
		return nil, err
	}
	s.rbac.RecordAuditLog(ctx, operator, PermAdminBoardsManage, "board.moderators", "board", &boardID,
		fmt.Sprintf("更新版块「%s」版主为：[%s]", b.Name, strings.Join(resolved, ", ")), ip)
	return resolved, nil
}

// DeleteBoard 校验版块下无有效主题后，在事务中清理版块关注关系、删除版块并刷新统计缓存。
func (s *AdminService) DeleteBoard(ctx context.Context, operator *model.User, id uint64, ip string) error {
	var b model.Board
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&b, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		var activeThreads int64
		if err := tx.Model(&model.Thread{}).
			Where("board_id = ? AND deleted_at IS NULL", id).Count(&activeThreads).Error; err != nil {
			return err
		}
		if activeThreads > 0 {
			return fmt.Errorf("%w: 该版块下仍有 %d 篇主题，请先转移或删除主题后再删除版块", ErrConflict, activeThreads)
		}
		if err := tx.Where("board_id = ?", id).Delete(&model.BoardFollow{}).Error; err != nil {
			return err
		}
		if err := tx.Where("board_id = ?", id).Delete(&model.BoardModerator{}).Error; err != nil {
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
	slotKey = strings.TrimSpace(slotKey)
	if title == "" || slotKey == "" {
		return fmt.Errorf("%w: 广告位标识与标题不能为空", ErrInvalidInput)
	}
	targetURL = strings.TrimSpace(targetURL)
	if targetURL != "" {
		isHTTP := strings.HasPrefix(targetURL, "http://") || strings.HasPrefix(targetURL, "https://")
		if !isHTTP && !IsSafeLocalPath(targetURL) {
			return fmt.Errorf("%w: 跳转链接仅支持 http(s):// 或站内相对路径", ErrInvalidInput)
		}
	}
	now := time.Now()
	if id == 0 {
		ad := model.AdSlot{
			SlotKey:     slotKey,
			Variant:     strings.TrimSpace(variant),
			Tag:         strings.TrimSpace(tag),
			Title:       title,
			Description: strings.TrimSpace(desc),
			CTAText:     strings.TrimSpace(cta),
			TargetURL:   targetURL,
			IsActive:    isActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := s.db.WithContext(ctx).Create(&ad).Error; err != nil {
			return err
		}
		if s.rdb != nil {
			_ = s.rdb.Del(ctx, activeAdsCacheKey).Err()
		}
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "ad.create", "ad", &ad.ID,
			fmt.Sprintf("新增广告位 [%s] %s", ad.SlotKey, ad.Title), ip)
		return nil
	}

	if err := s.db.WithContext(ctx).Model(&model.AdSlot{}).Where("id = ?", id).Updates(map[string]any{
		"variant":     strings.TrimSpace(variant),
		"tag":         strings.TrimSpace(tag),
		"title":       title,
		"description": strings.TrimSpace(desc),
		"cta_text":    strings.TrimSpace(cta),
		"target_url":  targetURL,
		"is_active":   isActive,
		"updated_at":  now,
	}).Error; err != nil {
		return err
	}
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, activeAdsCacheKey).Err()
	}
	s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "ad.update", "ad", &id,
		fmt.Sprintf("更新广告位 [%s] %s (启用:%v)", slotKey, title, isActive), ip)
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
	if len([]rune(title)) > model.MaxSysMsgTitleRunes {
		return fmt.Errorf("%w: 系统消息标题不能超过 %d 字", ErrInvalidInput, model.MaxSysMsgTitleRunes)
	}
	if len([]rune(content)) > model.MaxSysMsgContentRunes {
		return fmt.Errorf("%w: 系统消息正文不能超过 %d 字", ErrInvalidInput, model.MaxSysMsgContentRunes)
	}
	if link == "/" {
		link = ""
	}
	if link != "" && !IsSafeLocalPath(link) {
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

	// 默认全站广播：仅写入 1 条记录，读取时按用户合并展示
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
	// O(1) 递增全站通知版本号，使所有在线用户的未读红点即时刷新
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
