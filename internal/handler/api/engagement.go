package api

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/handler"
	"kubbsv2/internal/middleware"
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

// TipReply 处理使用金币打赏回复的 JSON API 请求。
func (h *Handler) TipReply(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	totalTips, balance, err := h.coinSvc.TipReply(c.Request.Context(), user.ID, id, 5)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"tips_total": totalTips, "balance": balance})
}

// BuyMedal 处理使用金币购买勋章的 JSON API 请求。
func (h *Handler) BuyMedal(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	balance, err := h.coinSvc.BuyMedal(c.Request.Context(), user.ID, id)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"balance": balance})
}

// EquipMedal 处理佩戴或卸下勋章的 JSON API 请求。
func (h *Handler) EquipMedal(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		MedalID *uint64 `json:"medal_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.coinSvc.EquipMedal(c.Request.Context(), user.ID, req.MedalID); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// BoostThread 处理使用金币推广主题的 JSON API 请求。
func (h *Handler) BoostThread(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		ThreadID uint64 `json:"thread_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	balance, err := h.coinSvc.BoostThread(c.Request.Context(), user.ID, req.ThreadID)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"balance": balance})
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
