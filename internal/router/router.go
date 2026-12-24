package router

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"kubbsv2/internal/config"
	adminhandler "kubbsv2/internal/handler/admin"
	apihandler "kubbsv2/internal/handler/api"
	pagehandler "kubbsv2/internal/handler/page"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/renderer"
	"kubbsv2/internal/service"
)

// Deps 聚合路由注册所需的全部依赖组件。
type Deps struct {
	Config   *config.Config
	DB       *gorm.DB
	RDB      *redis.Client
	Renderer *renderer.TemplateRenderer
	AuthSvc  *service.AuthService
	RBACSvc  *service.RBACService
	PageH    *pagehandler.Handler
	APIH     *apihandler.Handler
	AdminH   *adminhandler.Handler
}

// New 创建并配置 Gin 路由引擎，注册全局中间件、健康检查及前后台全部路由。
func New(deps Deps) *gin.Engine {
	r := gin.New()
	cfg := deps.Config
	if cfg == nil {
		cfg = &config.Config{}
		cfg.ApplyDefaults()
	}
	if err := r.SetTrustedProxies(cfg.Server.TrustedProxies); err != nil {
		slog.Warn("set trusted proxies failed", "proxies", cfg.Server.TrustedProxies, "error", err)
	}

	r.HTMLRender = deps.Renderer
	staticGroup := r.Group("/static", middleware.StaticSecurityHeaders(cfg.Upload.Dir))
	staticGroup.Static("/", "web/static")

	r.Use(
		middleware.RequestID(),
		middleware.SlogAccess(),
		gin.Recovery(),
		middleware.Theme(),
		middleware.Session(deps.AuthSvc, deps.RDB, cfg.Session.CookieName, cfg.Session.SecureCookie),
		middleware.CSRF(cfg.Session.SecureCookie),
	)

	registerHealthRoute(r, deps.DB, deps.RDB)
	registerPageRoutes(r, deps.PageH)
	registerAdminPageRoutes(r, deps.RBACSvc, deps.PageH, deps.AdminH)

	r.NoRoute(func(c *gin.Context) {
		deps.PageH.RenderError(c, http.StatusNotFound, "页面未找到", "你访问的页面不存在或已被移动。")
	})

	apiGroup := r.Group("/api/v1")
	registerAPIRoutes(apiGroup, deps.RDB, cfg.RateLimit, deps.APIH)
	registerAdminAPIRoutes(apiGroup, deps.RBACSvc, deps.AdminH)

	return r
}

// registerHealthRoute 注册 MySQL 与 Redis 探活健康检查接口。
func registerHealthRoute(r *gin.Engine, db *gorm.DB, rdb *redis.Client) {
	r.GET("/healthz", func(c *gin.Context) {
		if db == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "mysql_down"})
			return
		}
		sqlDB, err := db.DB()
		if err != nil || sqlDB == nil || sqlDB.PingContext(c.Request.Context()) != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "mysql_down"})
			return
		}
		if rdb == nil || rdb.Ping(c.Request.Context()).Err() != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "redis_down"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
}
