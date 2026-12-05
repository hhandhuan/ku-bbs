package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/handler"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/service"
)

// GetCaptcha 处理获取图形验证码挑战的 JSON API 请求。
func (h *Handler) GetCaptcha(c *gin.Context) {
	ch, err := h.captchaSvc.Generate(c.Request.Context())
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, ch)
}

// Register 处理用户注册的 JSON API 请求，校验验证码并建立登录会话。
func (h *Handler) Register(c *gin.Context) {
	var req struct {
		Username      string `json:"username" binding:"required"`
		Email         string `json:"email" binding:"required,email"`
		Password      string `json:"password" binding:"required,min=6"`
		InviteCode    string `json:"invite_code"`
		CaptchaID     string `json:"captcha_id" binding:"required"`
		CaptchaAnswer string `json:"captcha_answer" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.captchaSvc.Verify(c.Request.Context(), req.CaptchaID, req.CaptchaAnswer); err != nil {
		handler.JSONErr(c, err)
		return
	}
	user, sid, err := h.authSvc.Register(c.Request.Context(), req.Username, req.Email, req.Password, req.InviteCode)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	h.setSessionCookie(c, sid)
	handler.JSONOk(c, gin.H{"user": user})
}

// Login 处理用户登录的 JSON API 请求，校验验证码并建立登录会话。
func (h *Handler) Login(c *gin.Context) {
	var req struct {
		Account       string `json:"account" binding:"required"`
		Password      string `json:"password" binding:"required"`
		CaptchaID     string `json:"captcha_id" binding:"required"`
		CaptchaAnswer string `json:"captcha_answer" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.captchaSvc.Verify(c.Request.Context(), req.CaptchaID, req.CaptchaAnswer); err != nil {
		handler.JSONErr(c, err)
		return
	}
	user, sid, err := h.authSvc.Login(c.Request.Context(), req.Account, req.Password)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	h.setSessionCookie(c, sid)
	handler.JSONOk(c, gin.H{"user": user})
}

// Logout 处理用户退出登录的 JSON API 请求，销毁会话并清除 Cookie。
func (h *Handler) Logout(c *gin.Context) {
	if sid, err := c.Cookie(h.sessCfg.CookieName); err == nil {
		_ = h.authSvc.Logout(c.Request.Context(), sid)
	}
	c.SetCookie(h.sessCfg.CookieName, "", -1, "/", "", h.sessCfg.SecureCookie, true)
	handler.JSONOk(c, gin.H{"ok": true})
}

// SetTheme 处理切换页面明暗主题的 JSON API 请求，并将偏好写入 Cookie。
func (h *Handler) SetTheme(c *gin.Context) {
	var req struct {
		Theme string `json:"theme" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (req.Theme != "dark" && req.Theme != "light") {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(middleware.CookieTheme, req.Theme, 86400*365, "/", "", h.sessCfg.SecureCookie, false)
	handler.JSONOk(c, gin.H{"theme": req.Theme})
}
