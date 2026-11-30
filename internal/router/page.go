package router

import (
	"github.com/gin-gonic/gin"

	pagehandler "kubbsv2/internal/handler/page"
)

// registerPageRoutes 注册全部前台 SSR 页面路由。
func registerPageRoutes(r *gin.Engine, pageH *pagehandler.Handler) {
	r.GET("/", pageH.Home)
	r.GET("/boards", pageH.Boards)
	r.GET("/b/:slug", pageH.Board)
	r.GET("/t/:id", pageH.Thread)
	r.GET("/new", pageH.NewPost)
	r.GET("/t/:id/edit", pageH.EditPost)
	r.GET("/profile", pageH.Profile)
	r.GET("/u/:username", pageH.Profile)
	r.GET("/settings", pageH.Settings)
	r.GET("/coins", pageH.Coins)
	r.GET("/bookmarks", pageH.Bookmarks)
	r.GET("/leaderboard", pageH.Leaderboard)
	r.GET("/shop", pageH.Shop)
	r.GET("/notifications", pageH.Notifications)
	r.GET("/notifications/:id/go", pageH.ReadNotificationAndGo)
	r.GET("/notifications/announcement/:id/go", pageH.ReadAnnouncementAndGo)
	r.GET("/auth", pageH.Auth)
}
