package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/config"
	"kubbsv2/internal/service"
)

type Handler struct {
	authSvc       *service.AuthService
	forumSvc      *service.ForumService
	coinSvc       *service.CoinService
	socialSvc     *service.SocialService
	siteSvc       *service.SiteService
	rbacSvc       *service.RBACService
	captchaSvc    *service.CaptchaService
	engagementSvc *service.EngagementService
	sessCfg       config.SessionConfig
	uploadCfg     config.UploadConfig
}

// New 创建并返回 JSON API 处理器实例。
func New(
	authSvc *service.AuthService,
	forumSvc *service.ForumService,
	coinSvc *service.CoinService,
	socialSvc *service.SocialService,
	siteSvc *service.SiteService,
	rbacSvc *service.RBACService,
	captchaSvc *service.CaptchaService,
	engagementSvc *service.EngagementService,
	sessCfg config.SessionConfig,
	uploadCfg config.UploadConfig,
) *Handler {
	return &Handler{
		authSvc:       authSvc,
		forumSvc:      forumSvc,
		coinSvc:       coinSvc,
		socialSvc:     socialSvc,
		siteSvc:       siteSvc,
		rbacSvc:       rbacSvc,
		captchaSvc:    captchaSvc,
		engagementSvc: engagementSvc,
		sessCfg:       sessCfg,
		uploadCfg:     uploadCfg,
	}
}

// setSessionCookie 在响应中写入带 SameSite Lax 和 HttpOnly 属性的会话 Cookie。
func (h *Handler) setSessionCookie(c *gin.Context, sid string) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(h.sessCfg.CookieName, sid, h.sessCfg.TTLHours*3600, "/", "", h.sessCfg.SecureCookie, true)
}
