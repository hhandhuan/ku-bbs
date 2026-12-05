package api

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/handler"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/model"
	"kubbsv2/internal/service"
)

// CheckIn 处理用户每日签到的 JSON API 请求。
func (h *Handler) CheckIn(c *gin.Context) {
	user := middleware.CurrentUser(c)
	count, balance, streak, bonus, err := h.coinSvc.CheckIn(c.Request.Context(), user.ID)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{
		"checkin_count": count,
		"balance":       balance,
		"streak":        streak,
		"bonus":         bonus,
	})
}

// GetCheckinCalendar 处理获取当前用户签到日历数据的 JSON API 请求。
func (h *Handler) GetCheckinCalendar(c *gin.Context) {
	user := middleware.CurrentUser(c)
	cal := h.coinSvc.GetCheckinCalendar(c.Request.Context(), user.ID)
	handler.JSONOk(c, cal)
}

// RetroCheckIn 处理用户补签的 JSON API 请求。
func (h *Handler) RetroCheckIn(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		Date string `json:"date" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	streak, balance, spent, err := h.coinSvc.RetroCheckIn(c.Request.Context(), user.ID, req.Date)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"streak": streak, "balance": balance, "coins_spent": spent})
}

// ClaimDailyTask 处理领取每日任务奖励的 JSON API 请求。
func (h *Handler) ClaimDailyTask(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	coins, rep, balance, err := h.engagementSvc.ClaimDailyTask(c.Request.Context(), user.ID, req.Code)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"reward_coins": coins, "reward_rep": rep, "balance": balance})
}

// UnlockThreadContent 处理使用铜币解锁主题隐藏内容的 JSON API 请求。
func (h *Handler) UnlockThreadContent(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	balance, spent, err := h.coinSvc.UnlockThreadContent(c.Request.Context(), user.ID, id)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"balance": balance, "spent": spent})
}

// TipThread 处理使用金币打赏主题的 JSON API 请求。
func (h *Handler) TipThread(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		Amount int `json:"amount" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	totalTips, balance, err := h.coinSvc.TipThread(c.Request.Context(), user.ID, id, req.Amount)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"tips_total": totalTips, "balance": balance})
}

// TipReply 处理使用铜币打赏回复的 JSON API 请求，未指定金额时使用默认打赏额度。
func (h *Handler) TipReply(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		Amount int `json:"amount"`
	}
	_ = c.ShouldBindJSON(&req)
	if req.Amount == 0 {
		req.Amount = model.DefaultReplyTipCoins
	}
	totalTips, balance, err := h.coinSvc.TipReply(c.Request.Context(), user.ID, id, req.Amount)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"tips_total": totalTips, "balance": balance})
}

// BuyCustomRole 处理使用金币购买自定义头衔的 JSON API 请求。
func (h *Handler) BuyCustomRole(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		RoleTitle string `json:"role_title" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	balance, err := h.coinSvc.BuyCustomRole(c.Request.Context(), user.ID, req.RoleTitle)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"balance": balance})
}

// BuyInviteCode 处理使用金币购买邀请码的 JSON API 请求。
func (h *Handler) BuyInviteCode(c *gin.Context) {
	user := middleware.CurrentUser(c)
	code, balance, err := h.coinSvc.BuyInviteCode(c.Request.Context(), user.ID)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"code": code, "balance": balance})
}
