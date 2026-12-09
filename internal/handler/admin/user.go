package admin

import (
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/handler"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/model"
	"kubbsv2/internal/service"
)

// Users 渲染管理后台用户管理页面，支持按状态、角色与关键词分页检索。
func (h *Handler) Users(c *gin.Context) {
	ctx := c.Request.Context()
	kw := c.Query("q")
	statusFilter := c.DefaultQuery("status", "all")
	pageNum, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if pageNum < 1 {
		pageNum = 1
	}
	const pageSize = 20
	users, total, counts := h.adminSvc.ListUsersPage(ctx, kw, statusFilter, pageNum, pageSize)
	totalPages := int(math.Ceil(float64(total) / float64(pageSize)))
	if totalPages < 1 {
		totalPages = 1
	}

	ids := make([]uint64, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}

	data := h.adminBaseData(c, "管理后台 - 用户管理", "users")
	data["AdminQuery"] = kw
	data["UserStatusFilter"] = statusFilter
	data["UserCounts"] = counts
	data["Users"] = users
	data["TotalUsers"] = total
	data["Page"] = pageNum
	data["TotalPages"] = totalPages
	data["AllRoles"] = h.rbacSvc.ListRolesWithPermissions(ctx)
	data["UserRoleMap"] = h.rbacSvc.GetUserRoleMap(ctx, ids)
	c.HTML(http.StatusOK, "admin/users.html", data)
}

// RBAC 渲染管理后台角色与权限节点配置页面（按权限业务模块分组展示）。
func (h *Handler) RBAC(c *gin.Context) {
	ctx := c.Request.Context()
	allPerms := h.rbacSvc.ListAllPermissions(ctx)
	type permGroup struct {
		Name  string
		Perms []model.Permission
	}
	var groups []permGroup
	groupIdx := make(map[string]int)
	for _, p := range allPerms {
		gName := p.GroupName
		if gName == "" {
			gName = "通用管理"
		}
		idx, ok := groupIdx[gName]
		if !ok {
			idx = len(groups)
			groupIdx[gName] = idx
			groups = append(groups, permGroup{Name: gName})
		}
		groups[idx].Perms = append(groups[idx].Perms, p)
	}

	data := h.adminBaseData(c, "管理后台 - 权限节点", "rbac")
	data["Roles"] = h.rbacSvc.ListRolesWithPermissions(ctx)
	data["AllPerms"] = allPerms
	data["PermGroups"] = groups
	c.HTML(http.StatusOK, "admin/rbac.html", data)
}

// APIUpdateUserStatus 处理更新指定用户状态的后台接口请求。
func (h *Handler) APIUpdateUserStatus(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		Status int8 `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.UpdateUserStatus(c.Request.Context(), middleware.CurrentUser(c), id, req.Status, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APIResetUserPassword 处理管理员直接重置指定用户登录密码的后台接口请求。
func (h *Handler) APIResetUserPassword(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		NewPassword string `json:"new_password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.ResetUserPassword(c.Request.Context(), middleware.CurrentUser(c), id, req.NewPassword, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APIUpdateUsername 处理管理员修改指定用户名的后台接口请求。
func (h *Handler) APIUpdateUsername(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		Username string `json:"username" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.UpdateUsername(c.Request.Context(), middleware.CurrentUser(c), id, req.Username, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APIAdjustUserCoins 处理手动调整指定用户酷币余额的后台接口请求。
func (h *Handler) APIAdjustUserCoins(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		Delta  int    `json:"delta" binding:"required"`
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	balance, err := h.adminSvc.AdjustUserCoins(c.Request.Context(), middleware.CurrentUser(c), id, req.Delta, req.Reason, c.ClientIP())
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"balance": balance})
}

// APISetUserRoles 处理为指定用户分配角色的后台接口请求。
func (h *Handler) APISetUserRoles(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		RoleIDs []uint64 `json:"role_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.rbacSvc.SetUserRoles(c.Request.Context(), middleware.CurrentUser(c), id, req.RoleIDs, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APIUpdateRolePerms 处理更新指定角色权限集合的后台接口请求。
func (h *Handler) APIUpdateRolePerms(c *gin.Context) {
	roleID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		PermIDs []uint64 `json:"perm_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.rbacSvc.UpdateRolePermissions(c.Request.Context(), middleware.CurrentUser(c), roleID, req.PermIDs, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}
