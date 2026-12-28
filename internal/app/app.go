package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"kubbsv2/internal/config"
	"kubbsv2/internal/database"
	adminhandler "kubbsv2/internal/handler/admin"
	apihandler "kubbsv2/internal/handler/api"
	pagehandler "kubbsv2/internal/handler/page"
	"kubbsv2/internal/model"
	"kubbsv2/internal/renderer"
	"kubbsv2/internal/router"
	"kubbsv2/internal/service"
)

// App 持有服务运行期所需的底层连接、HTTP 服务与后台任务依赖。
type App struct {
	cfg      *config.Config
	db       *gorm.DB
	rdb      *redis.Client
	forumSvc *service.ForumService
	server   *http.Server
}

// New 初始化数据库、缓存、模板引擎、全部 Service/Handler 以及 HTTP 路由。
func New(cfg *config.Config) (*App, error) {
	isDebug := cfg.Server.Mode != "release"
	if !isDebug {
		gin.SetMode(gin.ReleaseMode)
	}

	db, err := database.NewMySQL(cfg.MySQL, isDebug)
	if err != nil {
		return nil, fmt.Errorf("connect mysql: %w", err)
	}
	if err := migrateIncrementalSchema(db); err != nil {
		return nil, err
	}
	rdb, err := database.NewRedis(cfg.Redis)
	if err != nil {
		return nil, fmt.Errorf("connect redis: %w", err)
	}

	tmplRenderer, err := renderer.New("web/templates", isDebug)
	if err != nil {
		return nil, fmt.Errorf("init template renderer: %w", err)
	}

	mdRenderer := service.NewMarkdownRenderer()
	rbacSvc := service.NewRBACService(db, rdb)
	siteSvc := service.NewSiteService(db, rdb, rbacSvc, cfg.Server.SiteName)
	siteSvc.EnsureDefaultLevels(context.Background())
	siteSvc.EnsureDefaultAchievements(context.Background())
	siteSvc.SyncBadgeStyles(context.Background())
	captchaSvc := service.NewCaptchaService(rdb, siteSvc)
	authSvc := service.NewAuthService(db, rdb, cfg.Session.TTLHours, siteSvc)
	forumSvc := service.NewForumService(db, rdb, mdRenderer, siteSvc)
	forumSvc.SetRBACService(rbacSvc)
	forumSvc.SetRuntimeWindows(cfg.Server.OnlineWindowMinutes, cfg.Server.ViewDedupMinutes)
	coinSvc := service.NewCoinService(db, rdb, siteSvc)
	engagementSvc := service.NewEngagementService(db, rdb, coinSvc, siteSvc)
	socialSvc := service.NewSocialService(db, rdb, siteSvc)
	adminSvc := service.NewAdminService(db, rdb, rbacSvc, siteSvc)

	pageH := pagehandler.New(authSvc, forumSvc, coinSvc, socialSvc, rbacSvc, siteSvc, captchaSvc, engagementSvc, cfg.Server.SiteName, cfg.Upload)
	apiH := apihandler.New(authSvc, forumSvc, coinSvc, socialSvc, siteSvc, rbacSvc, captchaSvc, engagementSvc, cfg.Session, cfg.Upload)
	adminH := adminhandler.New(pageH, adminSvc, rbacSvc, siteSvc, captchaSvc, cfg.Upload)

	engine := router.New(router.Deps{
		Config:   cfg,
		DB:       db,
		RDB:      rdb,
		Renderer: tmplRenderer,
		AuthSvc:  authSvc,
		RBACSvc:  rbacSvc,
		PageH:    pageH,
		APIH:     apiH,
		AdminH:   adminH,
	})

	return &App{
		cfg:      cfg,
		db:       db,
		rdb:      rdb,
		forumSvc: forumSvc,
		server: &http.Server{
			Addr:              cfg.Server.Addr,
			Handler:           engine,
			ReadHeaderTimeout: time.Duration(cfg.Server.ReadHeaderTimeoutSec) * time.Second,
		},
	}, nil
}

// Run 启动后台定时任务与 HTTP 服务，阻塞直到收到退出信号后执行优雅停机。
func (a *App) Run() error {
	bgCtx, bgCancel := context.WithCancel(context.Background())
	go a.startBackgroundWorkers(bgCtx)

	errCh := make(chan error, 1)
	go func() {
		slog.Info("kubbs server started", "addr", a.cfg.Server.Addr, "mode", a.cfg.Server.Mode)
		if err := a.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		bgCancel()
		return err
	case <-quit:
	}

	slog.Info("shutting down server...")
	bgCancel()
	a.shutdown()
	slog.Info("server exited cleanly")
	return nil
}

// startBackgroundWorkers 定时刷新 Redis 浏览量至数据库并清理过期在线活跃记录。
func (a *App) startBackgroundWorkers(ctx context.Context) {
	flushTicker := time.NewTicker(time.Duration(a.cfg.Server.FlushViewsSec) * time.Second)
	cleanTicker := time.NewTicker(time.Duration(a.cfg.Server.CleanOnlineSec) * time.Second)
	defer flushTicker.Stop()
	defer cleanTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-flushTicker.C:
			a.forumSvc.FlushViewsToDB(context.Background())
		case <-cleanTicker.C:
			a.forumSvc.CleanupOnlineUsers(context.Background())
		}
	}
}

// migrateIncrementalSchema 按需增量补齐新版本引入的数据表与版块准入列，不影响存量唯一索引命名。
func migrateIncrementalSchema(db *gorm.DB) error {
	if err := db.AutoMigrate(&model.ThreadUnlock{}, &model.ThreadMeToo{}); err != nil {
		return fmt.Errorf("migrate incremental tables: %w", err)
	}
	migrator := db.Migrator()
	hadPostPerm := migrator.HasColumn(&model.Board{}, "PostPerm")
	for _, col := range []string{"PostPerm", "MinPostLevel", "MinPostDays", "AllowReply"} {
		if !migrator.HasColumn(&model.Board{}, col) {
			if err := migrator.AddColumn(&model.Board{}, col); err != nil {
				return fmt.Errorf("add boards.%s: %w", col, err)
			}
		}
	}
	if !hadPostPerm {
		if err := db.Model(&model.Board{}).Where("slug = ?", "official-news").Update("post_perm", model.BoardPostPermStaffOnly).Error; err != nil {
			slog.Warn("init official-news board post_perm failed", "error", err)
		}
	}
	return nil
}

// shutdown 刷出剩余浏览量并依次关闭 HTTP 服务、Redis 与 MySQL 连接。
func (a *App) shutdown() {
	a.forumSvc.FlushViewsToDB(context.Background())

	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Duration(a.cfg.Server.ShutdownTimeoutSec)*time.Second)
	defer cancel()
	if err := a.server.Shutdown(shutdownCtx); err != nil {
		slog.Warn("http server shutdown failed", "error", err)
	}
	if err := a.rdb.Close(); err != nil {
		slog.Warn("redis close failed", "error", err)
	}
	if sqlDB, err := a.db.DB(); err == nil {
		if closeErr := sqlDB.Close(); closeErr != nil {
			slog.Warn("mysql close failed", "error", closeErr)
		}
	} else {
		slog.Warn("resolve sql db on shutdown failed", "error", err)
	}
}
