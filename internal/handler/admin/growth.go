package admin

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/handler"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/model"
	"kubbsv2/internal/service"
)

// Shop 渲染管理后台积分商城与勋章管理页面。
func (h *Handler) Shop(c *gin.Context) {
	ctx := c.Request.Context()
	data := h.adminBaseData(c, "管理后台 - 积分商城管理", "shop")
	data["MedalList"] = h.adminSvc.ListAllMedals(ctx)
	data["ShopItemList"] = h.adminSvc.ListAllShopItems(ctx)
	data["MedalIcons"] = model.MedalIcons
	data["MedalTones"] = model.MedalTones
	c.HTML(http.StatusOK, "admin/shop.html", data)
}

// Levels 渲染管理后台用户等级与权益配置页面。
func (h *Handler) Levels(c *gin.Context) {
	data := h.adminBaseData(c, "管理后台 - 等级与权益管理", "levels")
	data["LevelList"] = h.siteSvc.ListLevels(c.Request.Context())
	data["LevelTones"] = model.LevelTones
	c.HTML(http.StatusOK, "admin/levels.html", data)
}

// APISaveMedal 处理新增或更新勋章配置的后台接口请求。
func (h *Handler) APISaveMedal(c *gin.Context) {
	var req struct {
		ID          uint64 `json:"id"`
		Code        string `json:"code"`
		Name        string `json:"name" binding:"required"`
		Icon        string `json:"icon"`
		Tone        string `json:"tone"`
		Price       uint   `json:"price"`
		Description string `json:"description"`
		SortOrder   int    `json:"sort_order"`
		IsActive    bool   `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.SaveMedal(c.Request.Context(), middleware.CurrentUser(c),
		req.ID, req.Code, req.Name, req.Icon, req.Tone, req.Price, req.Description, req.SortOrder, req.IsActive, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APISaveShopItem 处理更新商城道具配置的后台接口请求。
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
