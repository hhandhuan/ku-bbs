package api

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/handler"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/service"
)

// ToggleFollowBoard 处理关注或取消关注版块的 JSON API 请求。
func (h *Handler) ToggleFollowBoard(c *gin.Context) {
	user := middleware.CurrentUser(c)
	followed, err := h.forumSvc.ToggleFollowBoard(c.Request.Context(), user.ID, c.Param("slug"))
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"followed": followed})
}

// CreateThread 处理发布新主题的 JSON API 请求。
func (h *Handler) CreateThread(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		BoardSlug   string             `json:"board_slug" binding:"required"`
		Title       string             `json:"title" binding:"required"`
		Content     string             `json:"content" binding:"required"`
		Tags        string             `json:"tags"`
		Poll        *service.PollInput `json:"poll"`
		BountyCoins uint               `json:"bounty_coins"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	tags := strings.FieldsFunc(req.Tags, func(r rune) bool { return r == ',' || r == '，' || r == ' ' })
	t, err := h.forumSvc.CreateThread(c.Request.Context(), user.ID, req.BoardSlug, req.Title, req.Content, tags, req.Poll, req.BountyCoins)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"id": t.ID})
}

// UpdateThread 处理编辑已有主题的 JSON API 请求。
func (h *Handler) UpdateThread(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		BoardSlug string `json:"board_slug" binding:"required"`
		Title     string `json:"title" binding:"required"`
		Content   string `json:"content" binding:"required"`
		Tags      string `json:"tags"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	tags := strings.FieldsFunc(req.Tags, func(r rune) bool { return r == ',' || r == '，' || r == ' ' })
	t, err := h.forumSvc.UpdateThread(c.Request.Context(), user.ID, id, req.BoardSlug, req.Title, req.Content, tags)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"id": t.ID})
}

// DeleteOwnThread 处理删除当前用户自己发布的主题的 JSON API 请求。
func (h *Handler) DeleteOwnThread(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	boardSlug, err := h.forumSvc.DeleteOwnThread(c.Request.Context(), user.ID, id)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"board_slug": boardSlug})
}

// AcceptBestAnswer 处理采纳悬赏主题最佳答案的 JSON API 请求。
func (h *Handler) AcceptBestAnswer(c *gin.Context) {
	user := middleware.CurrentUser(c)
	threadID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		ReplyID uint64 `json:"reply_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	rewarded, err := h.forumSvc.AcceptBestAnswer(c.Request.Context(), user.ID, threadID, req.ReplyID)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"rewarded": rewarded})
}

// CreateReply 处理在主题下发表回复的 JSON API 请求。
func (h *Handler) CreateReply(c *gin.Context) {
	user := middleware.CurrentUser(c)
	threadID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		Content      string  `json:"content" binding:"required"`
		QuoteReplyID *uint64 `json:"quote_reply_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	reply, err := h.forumSvc.CreateReply(c.Request.Context(), user.ID, threadID, req.QuoteReplyID, req.Content)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"reply": reply})
}

// UpdateOwnReply 处理编辑当前用户自己发表的回复的 JSON API 请求。
func (h *Handler) UpdateOwnReply(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		Content string `json:"content" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	reply, err := h.forumSvc.UpdateOwnReply(c.Request.Context(), user.ID, id, req.Content)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"reply": reply})
}

// DeleteOwnReply 处理删除当前用户自己发表的回复的 JSON API 请求。
func (h *Handler) DeleteOwnReply(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.forumSvc.DeleteOwnReply(c.Request.Context(), user.ID, id); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// ToggleLikeThread 处理点赞或取消点赞主题的 JSON API 请求。
func (h *Handler) ToggleLikeThread(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	liked, count, err := h.forumSvc.ToggleLikeThread(c.Request.Context(), user.ID, id)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"liked": liked, "count": count})
}

// ToggleLikeReply 处理点赞或取消点赞回复的 JSON API 请求。
func (h *Handler) ToggleLikeReply(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	liked, count, err := h.forumSvc.ToggleLikeReply(c.Request.Context(), user.ID, id)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"liked": liked, "count": count})
}

// ToggleBookmark 处理收藏或取消收藏主题的 JSON API 请求。
func (h *Handler) ToggleBookmark(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	bookmarked, err := h.forumSvc.ToggleBookmark(c.Request.Context(), user.ID, id)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"bookmarked": bookmarked})
}

// VotePoll 处理参与主题投票的 JSON API 请求。
func (h *Handler) VotePoll(c *gin.Context) {
	user := middleware.CurrentUser(c)
	pollID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		OptionIDs []uint64 `json:"option_ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	poll, err := h.forumSvc.VotePoll(c.Request.Context(), user.ID, pollID, req.OptionIDs)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"poll": poll})
}

// PreviewMarkdown 处理 Markdown 内容实时渲染预览的 JSON API 请求。
func (h *Handler) PreviewMarkdown(c *gin.Context) {
	var req struct {
		Content string `json:"content"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	handler.JSONOk(c, gin.H{"html": h.forumSvc.RenderPreviewHTML(req.Content)})
}

// ModerateThread 处理帖子详情页版主或管理员发起的快捷版务管理请求（置顶/加精/锁定/移动版块/删除）。
func (h *Handler) ModerateThread(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		Action          string `json:"action" binding:"required"`
		TargetBoardSlug string `json:"target_board_slug"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	boardSlug, err := h.forumSvc.ModerateThreadFront(c.Request.Context(), h.rbacSvc, user, id, req.Action, req.TargetBoardSlug, c.ClientIP())
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true, "board_slug": boardSlug})
}

// ModerateReply 处理版主或管理员在帖子详情页快捷移除违规楼层的请求。
func (h *Handler) ModerateReply(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.forumSvc.ModerateReplyFront(c.Request.Context(), h.rbacSvc, user, id, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// ToggleThreadMeToo 处理“同问”切换与顺手追加悬赏酷币的请求。
func (h *Handler) ToggleThreadMeToo(c *gin.Context) {
	user := middleware.CurrentUser(c)
	threadID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		AddCoins uint `json:"add_coins"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	res, err := h.forumSvc.ToggleThreadMeToo(c.Request.Context(), user.ID, threadID, req.AddCoins)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, res)
}

// GetReplyDialogue 返回指定回复所在的完整引用对话链供抽屉展示。
func (h *Handler) GetReplyDialogue(c *gin.Context) {
	replyID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	threadID, messages, err := h.forumSvc.GetReplyDialogueChain(c.Request.Context(), replyID)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"thread_id": threadID, "messages": messages})
}
