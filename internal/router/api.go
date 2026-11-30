package router

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	apihandler "kubbsv2/internal/handler/api"
	"kubbsv2/internal/middleware"
)

// registerAPIRoutes 注册前台公开接口及需登录态的 JSON API 路由。
func registerAPIRoutes(api *gin.RouterGroup, rdb *redis.Client, apiH *apihandler.Handler) {
	api.POST("/theme", apiH.SetTheme)
	api.GET("/captcha", middleware.RateLimit(rdb, "captcha", 30, time.Minute), apiH.GetCaptcha)
	api.POST("/auth/register", middleware.RateLimit(rdb, "register", 5, time.Minute), apiH.Register)
	api.POST("/auth/login", middleware.RateLimit(rdb, "login", 10, time.Minute), apiH.Login)
	api.POST("/auth/logout", apiH.Logout)

	authed := api.Group("", middleware.RequireAuthAPI())
	{
		// 版块与主题、回复互动
		authed.POST("/boards/:slug/follow", apiH.ToggleFollowBoard)
		authed.POST("/threads", middleware.RateLimit(rdb, "post", 3, 5*time.Minute), apiH.CreateThread)
		authed.PUT("/threads/:id", apiH.UpdateThread)
		authed.DELETE("/threads/:id", apiH.DeleteOwnThread)
		authed.POST("/threads/:id/accept", apiH.AcceptBestAnswer)
		authed.POST("/threads/:id/replies", middleware.RateLimit(rdb, "reply", 10, time.Minute), apiH.CreateReply)
		authed.PUT("/replies/:id", apiH.UpdateOwnReply)
		authed.DELETE("/replies/:id", apiH.DeleteOwnReply)
		authed.POST("/threads/:id/like", apiH.ToggleLikeThread)
		authed.POST("/threads/:id/bookmark", apiH.ToggleBookmark)
		authed.POST("/threads/:id/tip", apiH.TipThread)
		authed.POST("/polls/:id/vote", apiH.VotePoll)
		authed.POST("/replies/:id/like", apiH.ToggleLikeReply)
		authed.POST("/replies/:id/tip", apiH.TipReply)

		// 签到、每日任务与积分商城
		authed.POST("/checkin", apiH.CheckIn)
		authed.GET("/checkin/calendar", apiH.GetCheckinCalendar)
		authed.POST("/checkin/retro", apiH.RetroCheckIn)
		authed.POST("/tasks/claim", apiH.ClaimDailyTask)
		authed.POST("/shop/medals/:id/buy", apiH.BuyMedal)
		authed.POST("/shop/medals/equip", apiH.EquipMedal)
		authed.POST("/shop/boost", apiH.BoostThread)
		authed.POST("/shop/custom-role", apiH.BuyCustomRole)
		authed.POST("/shop/invite-code", apiH.BuyInviteCode)

		// 个人资料、装扮、通知、私信与上传
		authed.PUT("/profile", apiH.UpdateProfile)
		authed.PUT("/profile/password", apiH.ChangePassword)
		authed.POST("/profile/avatar/upload", middleware.RateLimit(rdb, "avatar", 5, 5*time.Minute), apiH.UploadCustomAvatar)
		authed.PUT("/profile/cover", apiH.UpdateCover)
		authed.POST("/profile/cover/upload", middleware.RateLimit(rdb, "cover", 5, 5*time.Minute), apiH.UploadCustomCover)
		authed.POST("/profile/achievement/equip", apiH.EquipAchievement)
		authed.PUT("/profile/pin-thread", apiH.PinProfileThread)
		authed.POST("/users/:username/follow", apiH.ToggleFollowUser)
		authed.POST("/markdown/preview", apiH.PreviewMarkdown)
		authed.POST("/reports", middleware.RateLimit(rdb, "report", 10, 5*time.Minute), apiH.CreateReport)
		authed.POST("/upload/image", middleware.RateLimit(rdb, "upload", 20, 5*time.Minute), apiH.UploadImage)
		authed.POST("/notifications/read-all", apiH.MarkAllNotificationsRead)
		authed.POST("/notifications/read", apiH.MarkOneNotificationRead)
		authed.POST("/messages", apiH.SendMessage)
	}
}
