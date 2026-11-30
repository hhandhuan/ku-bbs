package page

import (
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/middleware"
	"kubbsv2/internal/model"
	"kubbsv2/internal/service"
)

type Handler struct {
	authSvc       *service.AuthService
	forumSvc      *service.ForumService
	coinSvc       *service.CoinService
	socialSvc     *service.SocialService
	rbacSvc       *service.RBACService
	siteSvc       *service.SiteService
	engagementSvc *service.EngagementService
	siteName      string
	assetVersion  string
}

// New 创建并返回前端页面处理器实例。
func New(
	authSvc *service.AuthService,
	forumSvc *service.ForumService,
	coinSvc *service.CoinService,
	socialSvc *service.SocialService,
	rbacSvc *service.RBACService,
	siteSvc *service.SiteService,
	engagementSvc *service.EngagementService,
	siteName string,
) *Handler {
	return &Handler{
		authSvc:       authSvc,
		forumSvc:      forumSvc,
		coinSvc:       coinSvc,
		socialSvc:     socialSvc,
		rbacSvc:       rbacSvc,
		siteSvc:       siteSvc,
		engagementSvc: engagementSvc,
		siteName:      siteName,
		assetVersion:  fmt.Sprintf("%d", time.Now().Unix()),
	}
}

// BaseData 构建前端页面渲染所需的公共模板上下文数据。
func (h *Handler) BaseData(c *gin.Context, title, activeNav string) gin.H {
	user := middleware.CurrentUser(c)
	var unread int64
	if user != nil {
		unread = h.socialSvc.UnreadCount(c.Request.Context(), user.ID)
	}

	var flashMsg, flashType string
	if rawFlash, err := c.Cookie("kubbs_flash_tip"); err == nil && rawFlash != "" {
		c.SetCookie("kubbs_flash_tip", "", -1, "/", "", false, false)
		parts := strings.SplitN(rawFlash, "|", 2)
		if len(parts) == 2 {
			flashType = parts[0]
			flashMsg = parts[1]
		} else {
			flashType = "info"
			flashMsg = rawFlash
		}
	}

	siteCfg := service.DefaultSiteConfig(h.siteName)
	if h.siteSvc != nil {
		siteCfg = h.siteSvc.GetConfig(c.Request.Context())
	}

	var friendLinks []model.FriendLink
	if h.siteSvc != nil {
		friendLinks = h.siteSvc.ListActiveFriendLinks(c.Request.Context())
	}

	theme := c.GetString(middleware.CtxTheme)
	if _, err := c.Cookie("kubbs_theme"); err != nil && siteCfg.DefaultTheme == "dark" {
		theme = "dark"
	}

	return gin.H{
		"Title":          title + " - " + siteCfg.SiteName,
		"SiteName":       siteCfg.SiteName,
		"SiteConfig":     siteCfg,
		"FriendLinks":    friendLinks,
		"AssetVersion":   h.assetVersion,
		"ActiveNav":      activeNav,
		"Theme":          theme,
		"CSRFToken":      c.GetString(middleware.CtxCSRFToken),
		"CurrentUser":    user,
		"HasAdminAccess": h.rbacSvc != nil && h.rbacSvc.HasPermission(c.Request.Context(), user, service.PermAdminDashboard),
		"UnreadCount":    unread,
		"Ads":            h.socialSvc.GetActiveAds(c.Request.Context()),
		"Query":          c.Query("q"),
		"FlashTip": gin.H{
			"Message": flashMsg,
			"Type":    flashType,
		},
	}
}

// RenderError 渲染通用错误提示页面并返回指定 HTTP 状态码。
func (h *Handler) RenderError(c *gin.Context, status int, heading, msg string) {
	data := h.BaseData(c, heading, "")
	data["StatusCode"] = status
	data["ErrorHeading"] = heading
	data["ErrorMessage"] = msg
	c.HTML(status, "front/error.html", data)
}
