package api

import (
	"fmt"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/handler"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/service"
)

// SuggestUsers 返回编辑器 @ 提及用户候选列表，优先推荐同帖互动用户。
func (h *Handler) SuggestUsers(c *gin.Context) {
	user := middleware.CurrentUser(c)
	threadID, _ := strconv.ParseUint(c.Query("thread_id"), 10, 64)
	list := h.authSvc.SuggestUsers(c.Request.Context(), c.Query("q"), threadID, user.ID, 8)
	handler.JSONOk(c, gin.H{"users": list})
}

// GetUserCard 返回点击用户头像或昵称时弹出的公开个人信息卡片数据。
func (h *Handler) GetUserCard(c *gin.Context) {
	ctx := c.Request.Context()
	target, err := h.authSvc.GetUserByUsername(ctx, c.Param("username"))
	if err != nil {
		handler.JSONErr(c, err)
		return
	}

	viewer := middleware.CurrentUser(c)
	var viewerID uint64
	if viewer != nil {
		viewerID = viewer.ID
	}
	isSelf := viewerID > 0 && viewerID == target.ID
	isFollowing, followersCount, _ := h.authSvc.GetFollowStatus(ctx, viewerID, target.ID)
	threadsCount, repliesCount := h.forumSvc.CountUserContent(ctx, target.ID)

	var medal gin.H
	if ach := target.EquippedAchievementDef(); ach != nil {
		iconType := "text"
		if ach.IsImageIcon() {
			iconType = "image"
		} else if ach.IsBootstrapIcon() {
			iconType = "bi"
		}
		desc := ach.Description
		if desc == "" {
			desc = ach.MetricSummary()
		}
		medal = gin.H{
			"name":        ach.Name,
			"description": desc,
			"badge_class": ach.BadgeClass(),
			"show_icon":   ach.ShowBadgeIcon(),
			"icon":        ach.Icon,
			"icon_type":   iconType,
		}
	}

	modBoards := h.forumSvc.ListUserModeratedBoards(ctx, target.ID)
	modBoardItems := make([]gin.H, 0, len(modBoards))
	for _, b := range modBoards {
		modBoardItems = append(modBoardItems, gin.H{"name": b.Name, "slug": b.Slug})
	}

	handler.JSONOk(c, gin.H{
		"id":                target.ID,
		"username":          target.Username,
		"is_admin":          target.IsAdmin,
		"moderated_boards":  modBoardItems,
		"avatar_url":        target.AvatarURL(),
		"cover_url":         target.CoverURL(),
		"cover_pos_y":       target.SafeCoverPosY(),
		"bio":               target.Bio,
		"signature":         target.Signature,
		"joined_at":         target.CreatedAt.Format("2006-01-02"),
		"level_label":       target.LevelLabel(),
		"level_badge_class": target.LevelBadgeClass(),
		"level_badge_icon":  target.LevelBadgeIcon(),
		"medal":             medal,
		"reputation":        target.Reputation,
		"threads_count":     threadsCount,
		"replies_count":     repliesCount,
		"followers_count":   followersCount,
		"is_self":           isSelf,
		"is_following":      isFollowing,
		"is_logged_in":      viewerID > 0,
	})
}

// ToggleFollowUser 处理关注或取消关注指定用户的 JSON API 请求。
func (h *Handler) ToggleFollowUser(c *gin.Context) {
	user := middleware.CurrentUser(c)
	followed, followersCount, err := h.authSvc.ToggleFollowUser(c.Request.Context(), user.ID, c.Param("username"))
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"followed": followed, "followers_count": followersCount})
}

// RecentNotifications 返回当前用户最近 6 条通知，供顶部通知铃铛快捷浮层使用。
func (h *Handler) RecentNotifications(c *gin.Context) {
	user := middleware.CurrentUser(c)
	ctx := c.Request.Context()
	items, _, err := h.socialSvc.ListNotifications(ctx, user.ID, "all", 1, 6)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	type briefItem struct {
		ID        uint64 `json:"id"`
		Title     string `json:"title"`
		Content   string `json:"content"`
		Link      string `json:"link"`
		IsRead    bool   `json:"is_read"`
		CreatedAt string `json:"created_at"`
	}
	out := make([]briefItem, 0, len(items))
	for _, it := range items {
		out = append(out, briefItem{
			ID:        it.ID,
			Title:     it.Title,
			Content:   it.Content,
			Link:      it.Link,
			IsRead:    it.IsRead,
			CreatedAt: it.CreatedAt.Format("01-02 15:04"),
		})
	}
	handler.JSONOk(c, gin.H{"items": out})
}

// MarkAllNotificationsRead 处理将当前用户所有通知标记为已读的 JSON API 请求。
func (h *Handler) MarkAllNotificationsRead(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if err := h.socialSvc.MarkAllRead(c.Request.Context(), user.ID); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true, "unread_count": h.socialSvc.UnreadCount(c.Request.Context(), user.ID)})
}

// MarkOneNotificationRead 处理将单条通知或站内广播标记为已读的 JSON API 请求。
func (h *Handler) MarkOneNotificationRead(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		ID          uint64 `json:"id" binding:"required"`
		IsBroadcast bool   `json:"is_broadcast"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	unread := h.socialSvc.MarkOneRead(c.Request.Context(), user.ID, req.ID, req.IsBroadcast)
	handler.JSONOk(c, gin.H{"unread_count": unread})
}

// SendMessage 处理向指定用户发送私信的 JSON API 请求。
func (h *Handler) SendMessage(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		Peer    string `json:"peer" binding:"required"`
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	msg, err := h.socialSvc.SendMessage(c.Request.Context(), user.ID, req.Peer, req.Content)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"message": msg})
}

// CreateReport 处理提交内容举报的 JSON API 请求。
func (h *Handler) CreateReport(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		TargetType string `json:"target_type" binding:"required"`
		TargetID   uint64 `json:"target_id" binding:"required"`
		Reason     string `json:"reason" binding:"required"`
		Detail     string `json:"detail"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.siteSvc.CreateReport(c.Request.Context(), user.ID, req.TargetType, req.TargetID, req.Reason, req.Detail); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// UploadImage 处理上传帖子或评论图片的 JSON API 请求。
func (h *Handler) UploadImage(c *gin.Context) {
	maxMB := h.uploadCfg.MaxPostImageMB
	if maxMB <= 0 {
		maxMB = 5
	}
	uploaded, err := handler.SaveUploadedImage(c, handler.ImageUploadSpec{
		UploadDir:     h.uploadCfg.Dir,
		MaxBytes:      maxMB << 20,
		SubDirs:       []string{time.Now().Format("200601")},
		AllowGIF:      true,
		MissingErrMsg: fmt.Sprintf("请选择要上传的图片（不超过 %dMB）", maxMB),
		SizeErrMsg:    fmt.Sprintf("单张图片不能超过 %dMB", maxMB),
		TypeErrMsg:    "仅支持 JPG / PNG / GIF / WebP 格式图片",
	})
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"url": uploaded.URL})
}
