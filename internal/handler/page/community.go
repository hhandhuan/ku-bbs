package page

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/middleware"
	"kubbsv2/internal/model"
	"kubbsv2/internal/service"
)

// Leaderboard 渲染社区荣誉排行榜页面。
func (h *Handler) Leaderboard(c *gin.Context) {
	ctx := c.Request.Context()
	tab := c.DefaultQuery("tab", "reputation")
	if tab != "weekly" && tab != "answers" {
		tab = "reputation"
	}
	data := h.BaseData(c, "社区荣誉排行榜", "leaderboard")
	data["ActiveTab"] = tab
	if h.engagementSvc != nil {
		data["Entries"] = h.engagementSvc.GetLeaderboard(ctx, tab, 30)
		data["WeeklyTopRanks"] = h.engagementSvc.GetWeeklyTopRanks(ctx)
	}
	c.HTML(http.StatusOK, "front/leaderboard.html", data)
}

// Shop 渲染铜币积分商城页面，展示勋章、道具及邀请码信息。
func (h *Handler) Shop(c *gin.Context) {
	ctx := c.Request.Context()
	user := middleware.CurrentUser(c)
	medals, _ := h.coinSvc.ListMedals(ctx, user)
	threads, _, _ := h.forumSvc.ListThreads(ctx, service.ThreadListFilter{Page: 1, PageSize: 15})
	pinHours, pinLimit := h.coinSvc.GetBoostConfig(ctx)

	data := h.BaseData(c, "铜币积分商城", "shop")
	data["Medals"] = medals
	data["ShopItems"] = h.coinSvc.ListActiveShopItems(ctx)
	data["BoostCandidates"] = threads
	data["PinnedUsed"] = h.coinSvc.ActiveShopPinnedCount(ctx)
	data["PinnedLimit"] = pinLimit
	data["PinnedHours"] = pinHours
	if user != nil {
		data["InviteCodes"] = h.coinSvc.ListUserInviteCodes(ctx, user.ID)
	}
	c.HTML(http.StatusOK, "front/shop.html", data)
}

// Notifications 渲染消息通知与私信中心页面。
func (h *Handler) Notifications(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/auth?redirect=/notifications")
		return
	}
	ctx := c.Request.Context()
	tab := c.DefaultQuery("tab", "all")
	toUsername := strings.TrimSpace(c.Query("to"))

	var convs []service.ConversationSummary
	var activePeer *model.User
	var messages []model.DirectMessage

	if tab == "messages" {
		convs = h.socialSvc.ListConversations(ctx, user.ID)
		if toUsername != "" {
			if p, err := h.authSvc.GetUserByUsername(ctx, toUsername); err == nil {
				activePeer = p
			}
		}
		if activePeer == nil && len(convs) > 0 {
			p := convs[0].Peer
			activePeer = &p
		}
		if activePeer != nil {
			// Mark incoming DMs from activePeer as read BEFORE computing header unread badge
			h.socialSvc.MarkConversationRead(ctx, user.ID, activePeer.ID)
			convs = h.socialSvc.ListConversations(ctx, user.ID)
			messages = h.socialSvc.ListMessagesWithPeer(ctx, user.ID, activePeer.ID)
		}
	}

	data := h.BaseData(c, "消息与私信中心", "notifications")
	data["ActiveTab"] = tab
	data["UnreadDMCount"] = h.socialSvc.UnreadDMCount(ctx, user.ID)

	if tab == "messages" {
		data["Conversations"] = convs
		data["ActivePeer"] = activePeer
		data["Messages"] = messages
	} else {
		data["Notifications"] = h.socialSvc.ListNotifications(ctx, user.ID, tab)
	}
	c.HTML(http.StatusOK, "front/notifications.html", data)
}

// ReadNotificationAndGo 将指定通知标记为已读并跳转至目标链接。
func (h *Handler) ReadNotificationAndGo(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/auth?redirect=/notifications")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.Redirect(http.StatusFound, "/notifications")
		return
	}
	target := h.socialSvc.MarkOneReadAndGetLink(c.Request.Context(), user.ID, id)
	c.Redirect(http.StatusFound, target)
}

// ReadAnnouncementAndGo 将指定系统公告标记为已读并跳转至目标链接。
func (h *Handler) ReadAnnouncementAndGo(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/auth?redirect=/notifications")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.Redirect(http.StatusFound, "/notifications")
		return
	}
	target := h.socialSvc.MarkAnnouncementReadAndGetLink(c.Request.Context(), user.ID, id)
	c.Redirect(http.StatusFound, target)
}

// Auth 渲染登录与注册页面，已登录用户将重定向至首页。
func (h *Handler) Auth(c *gin.Context) {
	if middleware.CurrentUser(c) != nil {
		c.Redirect(http.StatusFound, "/")
		return
	}
	redirect := c.DefaultQuery("redirect", "/")
	if !strings.HasPrefix(redirect, "/") || strings.HasPrefix(redirect, "//") {
		redirect = "/"
	}
	data := h.BaseData(c, "登录与注册", "")
	data["Redirect"] = redirect
	c.HTML(http.StatusOK, "front/auth.html", data)
}
