package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/handler"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/service"
)

func (h *Handler) resolveClientTheme(c *gin.Context) string {
	theme := c.GetString(middleware.CtxTheme)
	if _, err := c.Cookie(middleware.CookieTheme); err != nil && h.siteSvc != nil {
		if h.siteSvc.GetConfig(c.Request.Context()).DefaultTheme == "dark" {
			theme = "dark"
		}
	}
	return theme
}

// GetCaptcha 处理获取图形或动态 GIF 验证码挑战的 JSON API 请求。
func (h *Handler) GetCaptcha(c *gin.Context) {
	scene := c.DefaultQuery("scene", "register")
	force := c.Query("force") == "1"
	theme := h.resolveClientTheme(c)
	ch, err := h.captchaSvc.GenerateForScene(c.Request.Context(), scene, theme, c.ClientIP(), force)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, ch)
}

// Register 处理用户注册的 JSON API 请求，强制校验验证码并建立登录会话。
func (h *Handler) Register(c *gin.Context) {
	var req struct {
		Username      string `json:"username" binding:"required"`
		Email         string `json:"email" binding:"required,email"`
		Password      string `json:"password" binding:"required,min=6"`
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
	user, sid, err := h.authSvc.Register(c.Request.Context(), req.Username, req.Email, req.Password)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	h.setSessionCookie(c, sid)
	handler.JSONOk(c, gin.H{"user": user})
}

// Login 处理用户登录的 JSON API 请求，按后台触发策略与失败风险计数动态校验验证码。
func (h *Handler) Login(c *gin.Context) {
	var req struct {
		Account       string `json:"account" binding:"required"`
		Password      string `json:"password" binding:"required"`
		CaptchaID     string `json:"captcha_id"`
		CaptchaAnswer string `json:"captcha_answer"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}

	ctx := c.Request.Context()
	ip := c.ClientIP()
	if h.captchaSvc.NeedsLoginCaptcha(ctx, ip, req.Account) {
		if err := h.captchaSvc.Verify(ctx, req.CaptchaID, req.CaptchaAnswer); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":             40001,
				"message":          err.Error(),
				"captcha_required": true,
			})
			return
		}
	}

	user, sid, err := h.authSvc.Login(ctx, req.Account, req.Password)
	if err != nil {
		nowRequired := h.captchaSvc.RecordLoginFailure(ctx, ip, req.Account)
		status := http.StatusInternalServerError
		code := 50000
		msg := "服务端内部错误"
		switch {
		case errors.Is(err, service.ErrInvalidInput):
			status = http.StatusBadRequest
			code = 40001
			msg = err.Error()
		case errors.Is(err, service.ErrForbidden):
			status = http.StatusForbidden
			code = 40301
			msg = err.Error()
		}
		c.JSON(status, gin.H{
			"code":             code,
			"message":          msg,
			"captcha_required": nowRequired,
		})
		return
	}

	h.captchaSvc.ClearLoginFailures(ctx, ip, req.Account)
	h.setSessionCookie(c, sid)
	handler.JSONOk(c, gin.H{"user": user})
}

// Logout 处理用户退出登录的 JSON API 请求，销毁会话并清除 Cookie。
func (h *Handler) Logout(c *gin.Context) {
	if sid, err := c.Cookie(h.sessCfg.CookieName); err == nil {
		if err := h.authSvc.Logout(c.Request.Context(), sid); err != nil {
			slog.Warn("logout session failed", "error", err)
		}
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
