package admin

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/handler"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/model"
	"kubbsv2/internal/service"
)

// Shop 渲染管理后台积分商城实用道具管理页面。
func (h *Handler) Shop(c *gin.Context) {
	ctx := c.Request.Context()
	data := h.adminBaseData(c, "管理后台 - 积分商城管理", "shop")
	data["ShopItemList"] = h.adminSvc.ListAllShopItems(ctx)
	data["RoleTagModes"] = model.RoleTagModes
	data["RoleTagTones"] = model.RoleTagTones
	data["RoleTagIcons"] = model.RoleTagIcons
	data["RoleTagShapes"] = model.RoleTagShapes
	c.HTML(http.StatusOK, "admin/shop.html", data)
}

// Achievements 渲染管理后台荣誉成就管理页面，展示成就列表及图标/配色/解锁指标选项。
func (h *Handler) Achievements(c *gin.Context) {
	ctx := c.Request.Context()
	data := h.adminBaseData(c, "管理后台 - 荣誉成就管理", "achievements")
	data["AchievementList"] = h.siteSvc.ListAllAchievements(ctx)
	data["DefaultMedalSVGs"] = model.DefaultMedalSVGs
	data["MedalIcons"] = model.MedalIcons
	data["MedalTones"] = model.MedalTones
	data["AchievementMetrics"] = model.AchievementMetrics
	data["AchievementBadgeStyle"] = model.ActiveAchievementBadgeConfig()
	data["BadgeVariants"] = model.BadgeVariants
	data["RoleTagShapes"] = model.RoleTagShapes
	c.HTML(http.StatusOK, "admin/achievements.html", data)
}

// APIUploadAchievementIcon 处理管理后台上传自定义成就图标（PNG/SVG/WebP/GIF）的接口请求。
func (h *Handler) APIUploadAchievementIcon(c *gin.Context) {
	maxKB := h.uploadCfg.MaxAchievementKB
	if maxKB <= 0 {
		maxKB = 512
	}
	uploaded, err := handler.SaveUploadedImage(c, handler.ImageUploadSpec{
		UploadDir:     h.uploadCfg.Dir,
		MaxBytes:      maxKB << 10,
		SubDirs:       []string{"achievements"},
		AllowGIF:      true,
		AllowSVG:      true,
		MissingErrMsg: fmt.Sprintf("请选择要上传的成就图标（不超过 %dKB）", maxKB),
		SizeErrMsg:    fmt.Sprintf("成就图标不能超过 %dKB", maxKB),
		TypeErrMsg:    "仅支持 PNG / SVG / WebP / GIF / JPG 格式图标",
	})
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"url": uploaded.URL})
}

// APISaveAchievement 处理新增或更新荣誉成就配置的后台接口请求。
func (h *Handler) APISaveAchievement(c *gin.Context) {
	var req struct {
		ID          uint64 `json:"id"`
		Code        string `json:"code"`
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
		Icon        string `json:"icon"`
		Tone        string `json:"tone"`
		Metric      string `json:"metric"`
		Threshold   uint   `json:"threshold"`
		SortOrder   int    `json:"sort_order"`
		IsActive    bool   `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.siteSvc.SaveAchievement(c.Request.Context(), middleware.CurrentUser(c),
		req.ID, req.Code, req.Name, req.Description, req.Icon, req.Tone, req.Metric, req.Threshold, req.SortOrder, req.IsActive, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APIDeleteAchievement 处理删除指定荣誉成就配置的后台接口请求。
func (h *Handler) APIDeleteAchievement(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.siteSvc.DeleteAchievement(c.Request.Context(), middleware.CurrentUser(c), id, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// Levels 渲染管理后台用户等级与权益配置页面。
func (h *Handler) Levels(c *gin.Context) {
	data := h.adminBaseData(c, "管理后台 - 等级与权益管理", "levels")
	data["LevelList"] = h.siteSvc.ListLevels(c.Request.Context())
	data["LevelTones"] = model.LevelTones
	data["LevelBadgeStyle"] = model.ActiveLevelBadgeConfig()
	data["BadgeVariants"] = model.BadgeVariants
	data["RoleTagShapes"] = model.RoleTagShapes
	data["LevelBadgeIcons"] = model.LevelBadgeIcons
	c.HTML(http.StatusOK, "admin/levels.html", data)
}

// APISaveLevelStyle 处理更新全站等级徽章全局样式的后台接口请求。
func (h *Handler) APISaveLevelStyle(c *gin.Context) {
	var req model.LevelBadgeConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.siteSvc.SaveLevelBadgeStyle(c.Request.Context(), middleware.CurrentUser(c), req, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APISaveAchievementStyle 处理更新全站荣誉成就徽章全局样式的后台接口请求。
func (h *Handler) APISaveAchievementStyle(c *gin.Context) {
	var req model.AchievementBadgeConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.siteSvc.SaveAchievementBadgeStyle(c.Request.Context(), middleware.CurrentUser(c), req, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APISaveShopItem 处理更新商城实用道具配置的后台接口请求。
func (h *Handler) APISaveShopItem(c *gin.Context) {
	var req struct {
		ID          uint64 `json:"id" binding:"required"`
		Name        string `json:"name" binding:"required"`
		Icon        string `json:"icon"`
		Tone        string `json:"tone"`
		Price       uint   `json:"price"`
		Description string `json:"description"`
		ConfigJSON  string `json:"config_json"`
		SortOrder   int    `json:"sort_order"`
		IsActive    bool   `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.SaveShopItem(c.Request.Context(), middleware.CurrentUser(c),
		req.ID, req.Name, req.Icon, req.Tone, req.Price, req.Description, req.ConfigJSON, req.SortOrder, req.IsActive, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APISaveLevel 处理保存用户等级与权益配置的后台接口请求。
func (h *Handler) APISaveLevel(c *gin.Context) {
	var req model.UserLevel
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.siteSvc.SaveLevel(c.Request.Context(), middleware.CurrentUser(c), req, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}
