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
	data["Entries"] = h.engagementSvc.GetLeaderboard(ctx, tab, model.LeaderboardDefaultLimit)
	data["WeeklyTopRanks"] = h.engagementSvc.GetWeeklyTopRanks(ctx)
	c.HTML(http.StatusOK, "front/leaderboard.html", data)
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

	pageNumber := func(name string) int {
		n, err := strconv.Atoi(c.Query(name))
		if err != nil || n < 1 || n > 1000000 {
			return 1
		}
		return n
	}
	page, history := pageNumber("page"), pageNumber("history")
	failed := func(err error) bool {
		if err == nil {
			return false
		}
		c.Error(err)
		h.RenderError(c, http.StatusInternalServerError, "消息加载失败", "请稍后重试")
		return true
	}
	var convs []service.ConversationSummary
	var activePeer *model.User
	var messages []model.DirectMessage
	var notifications []service.NotificationView
	var more, older bool
	var err error
	if tab == "messages" {
		convs, more, err = h.socialSvc.ListConversations(ctx, user.ID, page)
		if failed(err) {
			return
		}
		if toUsername != "" {
			activePeer, err = h.authSvc.GetUserByUsername(ctx, toUsername)
			if err != nil {
				h.RenderError(c, http.StatusNotFound, "用户不存在", "请重新选择会话")
				return
			}
		} else if len(convs) > 0 {
			activePeer = &convs[0].Peer
		}
		if activePeer != nil {
			messages, older, err = h.socialSvc.ListMessagesWithPeer(ctx, user.ID, activePeer.ID, history)
			if failed(err) || failed(h.socialSvc.MarkConversationRead(ctx, user.ID, activePeer.ID, messages)) {
				return
			}
		}
		if failed(h.socialSvc.FillConversationUnread(ctx, user.ID, convs)) {
			return
		}
	} else {
		if tab != "reply" && tab != "system" {
			tab = "all"
		}
		notifications, more, err = h.socialSvc.ListNotifications(ctx, user.ID, tab, page, 50)
		if failed(err) {
			return
		}
	}
	data := h.BaseData(c, "消息与私信中心", "notifications")
	data["ActiveTab"] = tab
	data["UnreadDMCount"] = h.socialSvc.UnreadDMCount(ctx, user.ID)
	data["Conversations"], data["ActivePeer"], data["Messages"] = convs, activePeer, messages
	data["Notifications"] = notifications
	data["Page"], data["HasNext"] = page, more
	data["History"], data["HasOlder"] = history, older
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
	data["LoginCaptchaRequired"] = h.captchaSvc != nil && h.captchaSvc.NeedsLoginCaptcha(c.Request.Context(), c.ClientIP(), "")
	c.HTML(http.StatusOK, "front/auth.html", data)
}
