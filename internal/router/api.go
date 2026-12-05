package router

import (
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"kubbsv2/internal/config"
	apihandler "kubbsv2/internal/handler/api"
	"kubbsv2/internal/middleware"
)

// registerAPIRoutes 注册前台公开接口及需登录态的 JSON API 路由，并应用配置的限流策略。
func registerAPIRoutes(api *gin.RouterGroup, rdb *redis.Client, rl config.RateLimitConfig, apiH *apihandler.Handler) {
	rlMiddleware := func(action string, rule config.RateRule) gin.HandlerFunc {
		return middleware.RateLimit(rdb, action, rule.Max, rule.Window())
	}

	api.POST("/theme", apiH.SetTheme)
	api.GET("/captcha", rlMiddleware("captcha", rl.Captcha), apiH.GetCaptcha)
	api.POST("/auth/register", rlMiddleware("register", rl.Register), apiH.Register)
	api.POST("/auth/login", rlMiddleware("login", rl.Login), apiH.Login)
	api.POST("/auth/logout", apiH.Logout)

	authed := api.Group("", middleware.RequireAuthAPI())
	{
		// 版块与主题、回复互动
		authed.POST("/boards/:slug/follow", apiH.ToggleFollowBoard)
		authed.POST("/threads", middleware.RequireActiveUserAPI(), rlMiddleware("post", rl.Post), apiH.CreateThread)
		authed.PUT("/threads/:id", middleware.RequireActiveUserAPI(), apiH.UpdateThread)
		authed.DELETE("/threads/:id", apiH.DeleteOwnThread)
		authed.POST("/threads/:id/moderate", middleware.RequireActiveUserAPI(), apiH.ModerateThread)
		authed.POST("/threads/:id/accept", apiH.AcceptBestAnswer)
		authed.POST("/threads/:id/replies", middleware.RequireActiveUserAPI(), rlMiddleware("reply", rl.Reply), apiH.CreateReply)
		authed.PUT("/replies/:id", middleware.RequireActiveUserAPI(), apiH.UpdateOwnReply)
		authed.DELETE("/replies/:id", apiH.DeleteOwnReply)
		authed.POST("/replies/:id/moderate", middleware.RequireActiveUserAPI(), apiH.ModerateReply)
		authed.POST("/threads/:id/like", apiH.ToggleLikeThread)
		authed.POST("/threads/:id/bookmark", apiH.ToggleBookmark)
		authed.POST("/threads/:id/tip", apiH.TipThread)
		authed.POST("/threads/:id/unlock", apiH.UnlockThreadContent)
		authed.POST("/polls/:id/vote", apiH.VotePoll)
		authed.POST("/replies/:id/like", apiH.ToggleLikeReply)
		authed.POST("/replies/:id/tip", apiH.TipReply)

		// 签到、每日任务与积分商城
		authed.POST("/checkin", apiH.CheckIn)
		authed.GET("/checkin/calendar", apiH.GetCheckinCalendar)
		authed.POST("/checkin/retro", apiH.RetroCheckIn)
		authed.POST("/tasks/claim", apiH.ClaimDailyTask)
		authed.POST("/shop/custom-role", apiH.BuyCustomRole)
		authed.POST("/shop/invite-code", apiH.BuyInviteCode)

		// 个人资料、装扮、通知、私信与上传
		authed.PUT("/profile", apiH.UpdateProfile)
		authed.PUT("/profile/password", apiH.ChangePassword)
		authed.POST("/profile/avatar/upload", rlMiddleware("avatar", rl.Avatar), apiH.UploadCustomAvatar)
		authed.PUT("/profile/cover", apiH.UpdateCover)
		authed.POST("/profile/cover/upload", rlMiddleware("cover", rl.Cover), apiH.UploadCustomCover)
		authed.POST("/profile/achievement/equip", apiH.EquipAchievement)
		authed.PUT("/profile/pin-thread", apiH.PinProfileThread)
		authed.GET("/users/suggest", apiH.SuggestUsers)
		authed.POST("/users/:username/follow", apiH.ToggleFollowUser)
		authed.POST("/markdown/preview", apiH.PreviewMarkdown)
		authed.POST("/reports", rlMiddleware("report", rl.Report), apiH.CreateReport)
		authed.POST("/upload/image", middleware.RequireActiveUserAPI(), rlMiddleware("upload", rl.Upload), apiH.UploadImage)
		authed.POST("/notifications/read-all", apiH.MarkAllNotificationsRead)
		authed.POST("/notifications/read", apiH.MarkOneNotificationRead)
		authed.POST("/messages", middleware.RequireActiveUserAPI(), apiH.SendMessage)
	}
}
