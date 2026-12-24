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

const (
	PermAdminDashboard     = "admin.dashboard"
	PermAdminUsersView     = "admin.users.view"
	PermAdminUsersManage   = "admin.users.manage"
	PermAdminThreadsManage = "admin.threads.manage"
	PermAdminBoardsManage  = "admin.boards.manage"
	PermAdminAdsManage     = "admin.ads.manage"
	PermAdminRBACManage    = "admin.rbac.manage"
	PermAdminLogsView      = "admin.logs.view"
	superAdminRoleCode     = "super_admin"
)

type RBACService struct {
	db  *gorm.DB
	rdb *redis.Client
}

// NewRBACService 创建基于角色的访问控制与审计日志服务实例。
func NewRBACService(db *gorm.DB, rdb *redis.Client) *RBACService {
	return &RBACService{db: db, rdb: rdb}
}

// GetUserPermissions 获取用户拥有的权限码集合，管理员返回全部权限，普通用户优先读取 Redis 缓存。
func (s *RBACService) GetUserPermissions(ctx context.Context, user *model.User) map[string]bool {
	perms := make(map[string]bool)
	if user == nil {
		return perms
	}
	if user.IsAdmin {
		all := s.ListAllPermissions(ctx)
		for _, p := range all {
			perms[p.Code] = true
		}
		// 兜底处理：防止权限表尚未初始化数据时列表为空
		perms[PermAdminDashboard] = true
		perms[PermAdminUsersView] = true
		perms[PermAdminUsersManage] = true
		perms[PermAdminThreadsManage] = true
		perms[PermAdminBoardsManage] = true
		perms[PermAdminAdsManage] = true
		perms[PermAdminRBACManage] = true
		perms[PermAdminLogsView] = true
		return perms
	}

	cacheKey := fmt.Sprintf("kubbs:perm:%d", user.ID)
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, cacheKey).Bytes(); err == nil {
			var codes []string
			if json.Unmarshal(raw, &codes) == nil {
				for _, c := range codes {
					perms[c] = true
				}
				return perms
			}
		}
	}

	codes, err := loadUserPermissionCodes(s.db.WithContext(ctx), user.ID)
	if err != nil {
		return perms
	}
	for _, c := range codes {
		perms[c] = true
	}
	if s.rdb != nil {
		if data, err := json.Marshal(codes); err == nil {
			_ = s.rdb.Set(ctx, cacheKey, data, UserPermsCacheTTL).Err()
		}
	}
	return perms
}

func loadUserPermissionCodes(db *gorm.DB, userID uint64) ([]string, error) {
	var codes []string
	err := db.Raw(`
		SELECT DISTINCT p.code
		FROM permissions p
		JOIN role_permissions rp ON rp.permission_id = p.id
		JOIN user_roles ur ON ur.role_id = rp.role_id
		WHERE ur.user_id = ?
	`, userID).Scan(&codes).Error
	return codes, err
}

// HasPermission 判断指定用户是否具备给定的权限码。
func (s *RBACService) HasPermission(ctx context.Context, user *model.User, permCode string) bool {
	if user == nil {
		return false
	}
	if user.IsAdmin {
		return true
	}
	return s.GetUserPermissions(ctx, user)[permCode]
}

// InvalidateUserPerms 清除指定用户在 Redis 中的权限缓存。
func (s *RBACService) InvalidateUserPerms(ctx context.Context, userID uint64) {
	if s.rdb == nil {
		return
	}
	_ = s.rdb.Del(ctx, fmt.Sprintf("kubbs:perm:%d", userID)).Err()
}

// ListAllPermissions 按 ID 升序查询所有系统权限定义。
func (s *RBACService) ListAllPermissions(ctx context.Context) []model.Permission {
	var list []model.Permission
	_ = s.db.WithContext(ctx).Order("id ASC").Find(&list).Error
	return list
}

// ListRolesWithPermissions 查询全部角色并预加载其关联的权限列表。
func (s *RBACService) ListRolesWithPermissions(ctx context.Context) []model.Role {
	var roles []model.Role
	_ = s.db.WithContext(ctx).Preload("Permissions").Order("id ASC").Find(&roles).Error
	return roles
}

// GetUserRoleMap 批量查询指定用户列表对应的角色 ID 映射。
func (s *RBACService) GetUserRoleMap(ctx context.Context, userIDs []uint64) map[uint64][]uint64 {
	res := make(map[uint64][]uint64)
	if len(userIDs) == 0 {
		return res
	}
	var rows []model.UserRole
	_ = s.db.WithContext(ctx).Where("user_id IN ?", userIDs).Find(&rows).Error
	for _, r := range rows {
		res[r.UserID] = append(res[r.UserID], r.RoleID)
	}
	return res
}

// dedupUint64 对无符号整数切片去重并保持原有顺序。
func dedupUint64(ids []uint64) []uint64 {
	if len(ids) <= 1 {
		return ids
	}
	seen := make(map[uint64]struct{}, len(ids))
	out := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func hasAllPermCodes(held map[string]bool, codes []string) bool {
	for _, code := range codes {
		if !held[code] {
			return false
		}
	}
	return true
}

// UpdateRolePermissions 在事务内重置角色的权限节点，失效受影响用户的权限缓存并记录审计日志。
func (s *RBACService) UpdateRolePermissions(ctx context.Context, operator *model.User, roleID uint64, permIDs []uint64, ip string) error {
	if !s.HasPermission(ctx, operator, PermAdminRBACManage) {
		return ErrForbidden
	}
	permIDs = dedupUint64(permIDs)
	now := time.Now()
	var role model.Role
	if err := s.db.WithContext(ctx).First(&role, roleID).Error; err != nil {
		return ErrNotFound
	}
	if role.Code == superAdminRoleCode && !operator.IsAdmin {
		return fmt.Errorf("%w: 仅超级管理员可修改超级管理员角色", ErrForbidden)
	}

	if !operator.IsAdmin {
		operatorPerms := s.GetUserPermissions(ctx, operator)
		var existingCodes []string
		if err := s.db.WithContext(ctx).Table("permissions p").
			Joins("JOIN role_permissions rp ON rp.permission_id = p.id").
			Where("rp.role_id = ?", roleID).
			Pluck("p.code", &existingCodes).Error; err != nil {
			return err
		}
		if !hasAllPermCodes(operatorPerms, existingCodes) {
			return fmt.Errorf("%w: 无权修改包含更高权限的角色", ErrForbidden)
		}
		if len(permIDs) > 0 {
			var targetCodes []string
			if err := s.db.WithContext(ctx).Model(&model.Permission{}).
				Where("id IN ?", permIDs).
				Pluck("code", &targetCodes).Error; err != nil {
				return err
			}
			if !hasAllPermCodes(operatorPerms, targetCodes) {
				return fmt.Errorf("%w: 不能授予超出自身范围的权限节点", ErrForbidden)
			}
		}
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("role_id = ?", roleID).Delete(&model.RolePermission{}).Error; err != nil {
			return err
		}
		for _, pid := range permIDs {
			if err := tx.Create(&model.RolePermission{
				RoleID:       roleID,
				PermissionID: pid,
				CreatedAt:    now,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	// 清除持有该角色的所有用户在 Redis 中的权限缓存
	var affectedUserIDs []uint64
	_ = s.db.WithContext(ctx).Model(&model.UserRole{}).Where("role_id = ?", roleID).Pluck("user_id", &affectedUserIDs).Error
	for _, uid := range affectedUserIDs {
		s.InvalidateUserPerms(ctx, uid)
	}

	s.RecordAuditLog(ctx, operator, PermAdminRBACManage, "rbac.role_perms", "role", &roleID,
		fmt.Sprintf("更新角色「%s」的权限节点，共 %d 项", role.Name, len(permIDs)), ip)
	return nil
}

// SetUserRoles 在事务内重新分配用户的角色列表，失效其权限缓存并记录审计日志。
func (s *RBACService) SetUserRoles(ctx context.Context, operator *model.User, targetUserID uint64, roleIDs []uint64, ip string) error {
	if !s.HasPermission(ctx, operator, PermAdminRBACManage) {
		return ErrForbidden
	}
	if !operator.IsAdmin && targetUserID == operator.ID {
		return fmt.Errorf("%w: 不能修改自己的角色分配", ErrForbidden)
	}
	roleIDs = dedupUint64(roleIDs)
	now := time.Now()
	var target model.User
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&target, targetUserID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if !operator.IsAdmin {
			var protectedRoles int64
			if err := tx.Table("roles").
				Where("code = ? AND (id IN ? OR id IN (SELECT role_id FROM user_roles WHERE user_id = ?))", superAdminRoleCode, roleIDs, targetUserID).
				Count(&protectedRoles).Error; err != nil {
				return err
			}
			if target.IsAdmin || protectedRoles > 0 {
				return fmt.Errorf("%w: 仅超级管理员可分配或修改超级管理员角色", ErrForbidden)
			}
			operatorPerms := s.GetUserPermissions(ctx, operator)
			targetCurrentCodes, err := loadUserPermissionCodes(tx, targetUserID)
			if err != nil {
				return err
			}
			if !hasAllPermCodes(operatorPerms, targetCurrentCodes) {
				return fmt.Errorf("%w: 无权修改更高权限成员的角色", ErrForbidden)
			}
			if len(roleIDs) > 0 {
				var assignCodes []string
				if err := tx.Table("permissions p").
					Joins("JOIN role_permissions rp ON rp.permission_id = p.id").
					Where("rp.role_id IN ?", roleIDs).
					Distinct("p.code").
					Pluck("p.code", &assignCodes).Error; err != nil {
					return err
				}
				if !hasAllPermCodes(operatorPerms, assignCodes) {
					return fmt.Errorf("%w: 不能分配超出自身权限范围的角色", ErrForbidden)
				}
			}
		}
		if err := tx.Where("user_id = ?", targetUserID).Delete(&model.UserRole{}).Error; err != nil {
			return err
		}
		for _, rid := range roleIDs {
			if err := tx.Create(&model.UserRole{
				UserID:    targetUserID,
				RoleID:    rid,
				CreatedAt: now,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	s.InvalidateUserPerms(ctx, targetUserID)
	s.RecordAuditLog(ctx, operator, PermAdminRBACManage, "user.roles", "user", &targetUserID,
		fmt.Sprintf("为用户「%s」重新分配角色（共 %d 个）", target.Username, len(roleIDs)), ip)
	return nil
}

// RecordAuditLog 写入一条后台管理操作审计日志。
func (s *RBACService) RecordAuditLog(ctx context.Context, operator *model.User, permCode, action, targetType string, targetID *uint64, detail, ip string) {
	if operator == nil {
		return
	}
	logDBErr("rbac.record_audit_log", s.db.WithContext(ctx).Create(&model.AuditLog{
		OperatorID:     operator.ID,
		OperatorName:   operator.Username,
		PermissionCode: permCode,
		Action:         action,
		TargetType:     targetType,
		TargetID:       targetID,
		Detail:         detail,
		IP:             ip,
		CreatedAt:      time.Now(),
	}).Error, "action", action, "operator_id", operator.ID)
}

// ListAuditLogs 按关键词筛选并倒序查询最近的操作审计日志。
func (s *RBACService) ListAuditLogs(ctx context.Context, keyword string, limit int) []model.AuditLog {
	logs, _ := s.ListAuditLogsPage(ctx, keyword, "", 1, limit)
	return logs
}

// ListAuditLogsPage 按模块权限码、关键词及分页参数倒序查询审计日志与总记录数。
func (s *RBACService) ListAuditLogsPage(ctx context.Context, keyword, permFilter string, page, pageSize int) ([]model.AuditLog, int64) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 25
	}
	q := s.db.WithContext(ctx).Model(&model.AuditLog{})
	if pf := strings.TrimSpace(permFilter); pf != "" && pf != "all" {
		q = q.Where("permission_code = ?", pf)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + escapeLikeKeyword(kw) + "%"
		q = q.Where("operator_name LIKE ? OR action LIKE ? OR detail LIKE ? OR ip LIKE ?", like, like, like, like)
	}
	var total int64
	_ = q.Count(&total).Error
	var logs []model.AuditLog
	_ = q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&logs).Error
	return logs, total
}
