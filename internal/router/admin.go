package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	adminhandler "kubbsv2/internal/handler/admin"
	pagehandler "kubbsv2/internal/handler/page"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/service"
)

// registerAdminPageRoutes 注册受 RBAC 权限节点守卫的管理后台 SSR 页面路由。
func registerAdminPageRoutes(r *gin.Engine, rbacSvc *service.RBACService, pageH *pagehandler.Handler, adminH *adminhandler.Handler) {
	onAdminForbidden := func(c *gin.Context, permCode string) {
		pageH.RenderError(c, http.StatusForbidden, "无权访问管理后台", "当前账号缺少权限节点 ["+permCode+"]，请联系超级管理员分配。")
	}

	adminPages := r.Group("/admin")
	{
		adminPages.GET("", middleware.RequirePermPage(rbacSvc, service.PermAdminDashboard, onAdminForbidden), adminH.Dashboard)
		adminPages.GET("/users", middleware.RequirePermPage(rbacSvc, service.PermAdminUsersView, onAdminForbidden), adminH.Users)
		adminPages.GET("/threads", middleware.RequirePermPage(rbacSvc, service.PermAdminThreadsManage, onAdminForbidden), adminH.Threads)
		adminPages.GET("/reports", middleware.RequirePermPage(rbacSvc, service.PermAdminThreadsManage, onAdminForbidden), adminH.Reports)
		adminPages.GET("/recycle", middleware.RequirePermPage(rbacSvc, service.PermAdminThreadsManage, onAdminForbidden), adminH.Recycle)
		adminPages.GET("/templates", middleware.RequirePermPage(rbacSvc, service.PermAdminThreadsManage, onAdminForbidden), adminH.Templates)
		adminPages.GET("/boards", middleware.RequirePermPage(rbacSvc, service.PermAdminBoardsManage, onAdminForbidden), adminH.Boards)
		adminPages.GET("/shop", middleware.RequirePermPage(rbacSvc, service.PermAdminAdsManage, onAdminForbidden), adminH.Shop)
		adminPages.GET("/achievements", middleware.RequirePermPage(rbacSvc, service.PermAdminAdsManage, onAdminForbidden), adminH.Achievements)
		adminPages.GET("/ads", middleware.RequirePermPage(rbacSvc, service.PermAdminAdsManage, onAdminForbidden), adminH.Ads)
		adminPages.GET("/announcements", middleware.RequirePermPage(rbacSvc, service.PermAdminAdsManage, onAdminForbidden), adminH.Announcements)
		adminPages.GET("/links", middleware.RequirePermPage(rbacSvc, service.PermAdminAdsManage, onAdminForbidden), adminH.Links)
		adminPages.GET("/levels", middleware.RequirePermPage(rbacSvc, service.PermAdminAdsManage, onAdminForbidden), adminH.Levels)
		adminPages.GET("/settings", middleware.RequirePermPage(rbacSvc, service.PermAdminAdsManage, onAdminForbidden), adminH.Settings)
		adminPages.GET("/security", middleware.RequirePermPage(rbacSvc, service.PermAdminAdsManage, onAdminForbidden), adminH.Security)
		adminPages.GET("/rbac", middleware.RequirePermPage(rbacSvc, service.PermAdminRBACManage, onAdminForbidden), adminH.RBAC)
		adminPages.GET("/logs", middleware.RequirePermPage(rbacSvc, service.PermAdminLogsView, onAdminForbidden), adminH.Logs)
	}
}

// registerAdminAPIRoutes 注册受 RBAC 权限节点守卫的管理后台 JSON API 路由。
func registerAdminAPIRoutes(api *gin.RouterGroup, rbacSvc *service.RBACService, adminH *adminhandler.Handler) {
	adminAPI := api.Group("/admin")
	{
		adminAPI.PUT("/users/:id/status", middleware.RequirePermAPI(rbacSvc, service.PermAdminUsersManage), adminH.APIUpdateUserStatus)
		adminAPI.PUT("/users/:id/password", middleware.RequirePermAPI(rbacSvc, service.PermAdminUsersManage), adminH.APIResetUserPassword)
		adminAPI.POST("/users/:id/coins", middleware.RequirePermAPI(rbacSvc, service.PermAdminUsersManage), adminH.APIAdjustUserCoins)
		adminAPI.PUT("/users/:id/roles", middleware.RequirePermAPI(rbacSvc, service.PermAdminUsersManage), adminH.APISetUserRoles)
		adminAPI.POST("/threads/:id/moderate", middleware.RequirePermAPI(rbacSvc, service.PermAdminThreadsManage), adminH.APIModerateThread)
		adminAPI.POST("/reports/:id/resolve", middleware.RequirePermAPI(rbacSvc, service.PermAdminThreadsManage), adminH.APIResolveReport)
		adminAPI.POST("/recycle", middleware.RequirePermAPI(rbacSvc, service.PermAdminThreadsManage), adminH.APIRecycleAction)
		adminAPI.POST("/templates", middleware.RequirePermAPI(rbacSvc, service.PermAdminThreadsManage), adminH.APISavePostTemplate)
		adminAPI.DELETE("/templates/:id", middleware.RequirePermAPI(rbacSvc, service.PermAdminThreadsManage), adminH.APIDeletePostTemplate)
		adminAPI.POST("/boards", middleware.RequirePermAPI(rbacSvc, service.PermAdminBoardsManage), adminH.APISaveBoard)
		adminAPI.PUT("/boards/:id/moderators", middleware.RequirePermAPI(rbacSvc, service.PermAdminBoardsManage), adminH.APISetBoardModerators)
		adminAPI.DELETE("/boards/:id", middleware.RequirePermAPI(rbacSvc, service.PermAdminBoardsManage), adminH.APIDeleteBoard)
		adminAPI.POST("/board-categories", middleware.RequirePermAPI(rbacSvc, service.PermAdminBoardsManage), adminH.APISaveBoardCategory)
		adminAPI.DELETE("/board-categories/:id", middleware.RequirePermAPI(rbacSvc, service.PermAdminBoardsManage), adminH.APIDeleteBoardCategory)
		adminAPI.POST("/achievements", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APISaveAchievement)
		adminAPI.POST("/achievements/style", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APISaveAchievementStyle)
		adminAPI.DELETE("/achievements/:id", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APIDeleteAchievement)
		adminAPI.POST("/achievements/upload", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APIUploadAchievementIcon)
		adminAPI.POST("/shop/items", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APISaveShopItem)
		adminAPI.POST("/ads", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APISaveAd)
		adminAPI.POST("/announcements", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APISendSystemMessage)
		adminAPI.DELETE("/announcements/:id", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APIWithdrawAnnouncement)
		adminAPI.POST("/links", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APISaveFriendLink)
		adminAPI.DELETE("/links/:id", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APIDeleteFriendLink)
		adminAPI.POST("/levels", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APISaveLevel)
		adminAPI.POST("/levels/style", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APISaveLevelStyle)
		adminAPI.POST("/settings", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APISaveSettings)
		adminAPI.POST("/settings/brand-upload", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APIUploadBrandAsset)
		adminAPI.POST("/security", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APISaveSecurity)
		adminAPI.GET("/captcha/preview", middleware.RequirePermAPI(rbacSvc, service.PermAdminAdsManage), adminH.APIPreviewCaptcha)
		adminAPI.PUT("/rbac/roles/:id/perms", middleware.RequirePermAPI(rbacSvc, service.PermAdminRBACManage), adminH.APIUpdateRolePerms)
	}
}
