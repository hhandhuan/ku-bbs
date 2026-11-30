package admin

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/handler"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/service"
)

// Ads 渲染管理后台广告位管理页面。
func (h *Handler) Ads(c *gin.Context) {
	data := h.adminBaseData(c, "管理后台 - 广告位管理", "ads")
	data["AdList"] = h.adminSvc.ListAllAds(c.Request.Context())
	c.HTML(http.StatusOK, "admin/ads.html", data)
}

// Announcements 渲染管理后台系统消息推送页面。
func (h *Handler) Announcements(c *gin.Context) {
	data := h.adminBaseData(c, "管理后台 - 系统消息推送", "announcements")
	data["Announcements"] = h.adminSvc.ListAnnouncements(c.Request.Context())
	c.HTML(http.StatusOK, "admin/announcements.html", data)
}

// Links 渲染管理后台友情链接管理页面。
func (h *Handler) Links(c *gin.Context) {
	data := h.adminBaseData(c, "管理后台 - 友情链接", "links")
	data["FriendLinkList"] = h.siteSvc.ListAllFriendLinks(c.Request.Context())
	c.HTML(http.StatusOK, "admin/links.html", data)
}

// APISaveAd 处理新增或更新广告位配置的后台接口请求。
func (h *Handler) APISaveAd(c *gin.Context) {
	var req struct {
		ID          uint64 `json:"id"`
		SlotKey     string `json:"slot_key" binding:"required"`
		Variant     string `json:"variant"`
		Tag         string `json:"tag"`
		Title       string `json:"title" binding:"required"`
		Description string `json:"description"`
		CTAText     string `json:"cta_text"`
		TargetURL   string `json:"target_url"`
		IsActive    bool   `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.SaveAd(c.Request.Context(), middleware.CurrentUser(c),
		req.ID, req.SlotKey, req.Variant, req.Tag, req.Title, req.Description, req.CTAText, req.TargetURL, req.IsActive, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APISendSystemMessage 处理发送全站或定向系统消息的后台接口请求。
func (h *Handler) APISendSystemMessage(c *gin.Context) {
	var req struct {
		Scope          string `json:"scope"`
		TargetUsername string `json:"target_username"`
		Title          string `json:"title" binding:"required"`
		Content        string `json:"content"`
		Link           string `json:"link"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.SendSystemMessage(c.Request.Context(), middleware.CurrentUser(c),
		req.Scope, req.TargetUsername, req.Title, req.Content, req.Link, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APIWithdrawAnnouncement 处理撤回指定系统公告的后台接口请求。
func (h *Handler) APIWithdrawAnnouncement(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.WithdrawAnnouncement(c.Request.Context(), middleware.CurrentUser(c), id, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APISaveFriendLink 处理新增或更新友情链接的后台接口请求。
func (h *Handler) APISaveFriendLink(c *gin.Context) {
	var req struct {
		ID          uint64 `json:"id"`
		Name        string `json:"name" binding:"required"`
		URL         string `json:"url" binding:"required"`
		Description string `json:"description"`
		SortOrder   int    `json:"sort_order"`
		IsActive    bool   `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.siteSvc.SaveFriendLink(c.Request.Context(), middleware.CurrentUser(c),
		req.ID, req.Name, req.URL, req.Description, req.SortOrder, req.IsActive, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APIDeleteFriendLink 处理删除指定友情链接的后台接口请求。
func (h *Handler) APIDeleteFriendLink(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.siteSvc.DeleteFriendLink(c.Request.Context(), middleware.CurrentUser(c), id, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}
