package api

import (
	"errors"
	"fmt"
	"io"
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

// UnlockThreadContent 处理使用酷币解锁主题隐藏内容的 JSON API 请求。
func (h *Handler) UnlockThreadContent(c *gin.Context) {
	user := middleware.CurrentUser(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		Price uint `json:"price" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, fmt.Errorf("%w: 请刷新页面后重新确认解锁价格", service.ErrInvalidInput))
		return
	}
	balance, spent, err := h.coinSvc.UnlockThreadContent(c.Request.Context(), user.ID, id, req.Price)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"balance": balance, "spent": spent})
}

// TipThread 处理使用酷币打赏主题的 JSON API 请求。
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

// TipReply 处理使用酷币打赏回复的 JSON API 请求，未指定金额时使用默认打赏额度。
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
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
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
