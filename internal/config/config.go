package config

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config 应用全局配置，对应 configs/config.yaml 顶层结构。
type Config struct {
	Server    ServerConfig    `mapstructure:"server"`     // HTTP 服务与后台任务配置
	MySQL     MySQLConfig     `mapstructure:"mysql"`      // MySQL 数据库连接配置
	Redis     RedisConfig     `mapstructure:"redis"`      // Redis 缓存与会话存储配置
	Session   SessionConfig   `mapstructure:"session"`    // 登录会话 Cookie 配置
	Upload    UploadConfig    `mapstructure:"upload"`     // 静态文件上传目录与体积限制
	RateLimit RateLimitConfig `mapstructure:"rate_limit"` // 各类写接口限流规则
}

// ServerConfig HTTP 服务运行参数与定时任务周期配置。
type ServerConfig struct {
	Addr                 string   `mapstructure:"addr"`                    // 服务监听地址，如 ":8080"
	Mode                 string   `mapstructure:"mode"`                    // Gin 运行模式：debug 或 release
	LogLevel             string   `mapstructure:"log_level"`               // 日志级别（debug/info/warn/error，留空随 mode 切换）
	SiteName             string   `mapstructure:"site_name"`               // 默认站点名称（后台未配置时回退使用）
	TrustedProxies       []string `mapstructure:"trusted_proxies"`         // 受信任反向代理 IP/CIDR 列表
	ReadHeaderTimeoutSec int      `mapstructure:"read_header_timeout_sec"` // 读取请求头超时时间（秒）
	ShutdownTimeoutSec   int      `mapstructure:"shutdown_timeout_sec"`    // 优雅停机最大等待时间（秒）
	FlushViewsSec        int      `mapstructure:"flush_views_sec"`         // 主题浏览量批量落库周期（秒）
	CleanOnlineSec       int      `mapstructure:"clean_online_sec"`        // 过期在线用户清理周期（秒）
	OnlineWindowMinutes  int      `mapstructure:"online_window_minutes"`   // 判定用户在线的活跃时间窗口（分钟）
	ViewDedupMinutes     int      `mapstructure:"view_dedup_minutes"`      // 同一访问者浏览量去重窗口（分钟）
}

// SlogLevel 解析并返回配置的日志级别，未指定时按运行模式自动选择（debug 模式输出 Debug，release 输出 Info）。
func (s ServerConfig) SlogLevel() slog.Level {
	switch strings.ToLower(strings.TrimSpace(s.LogLevel)) {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		if s.Mode != "release" {
			return slog.LevelDebug
		}
		return slog.LevelInfo
	}
}

// MySQLConfig MySQL 连接串与连接池参数配置。
type MySQLConfig struct {
	DSN                    string `mapstructure:"dsn"`                       // MySQL 连接字符串
	MaxOpenConns           int    `mapstructure:"max_open_conns"`            // 连接池最大打开连接数
	MaxIdleConns           int    `mapstructure:"max_idle_conns"`            // 连接池最大空闲连接数
	ConnMaxLifetimeMinutes int    `mapstructure:"conn_max_lifetime_minutes"` // 单连接最长复用时间（分钟）
	ConnMaxIdleMinutes     int    `mapstructure:"conn_max_idle_minutes"`     // 单连接最大空闲时间（分钟）
}

// RedisConfig Redis 地址、鉴权与连接池配置。
type RedisConfig struct {
	Addr         string `mapstructure:"addr"`           // Redis 服务地址，如 "127.0.0.1:6379"
	Password     string `mapstructure:"password"`       // Redis 访问密码（无密码留空）
	DB           int    `mapstructure:"db"`             // 使用的 Redis 数据库编号
	PoolSize     int    `mapstructure:"pool_size"`      // 连接池最大连接数
	MinIdleConns int    `mapstructure:"min_idle_conns"` // 连接池最小空闲连接数
}

// SessionConfig 用户登录会话 Cookie 配置。
type SessionConfig struct {
	CookieName   string `mapstructure:"cookie_name"`   // 会话 Cookie 名称
	TTLHours     int    `mapstructure:"ttl_hours"`     // 登录会话有效期（小时）
	SecureCookie bool   `mapstructure:"secure_cookie"` // 是否仅在 HTTPS 下传输 Cookie
}

// UploadConfig 图片上传目录与各类资源体积上限配置。
type UploadConfig struct {
	Dir              string `mapstructure:"dir"`                // 上传文件保存根目录
	MaxPostImageMB   int64  `mapstructure:"max_post_image_mb"`  // 帖子与回复图片体积上限（MB）
	MaxAvatarMB      int64  `mapstructure:"max_avatar_mb"`      // 自定义头像体积上限（MB）
	MaxCoverMB       int64  `mapstructure:"max_cover_mb"`       // 个人主页封面体积上限（MB）
	MaxBrandKB       int64  `mapstructure:"max_brand_kb"`       // 站点 Logo / Favicon 体积上限（KB）
	MaxAchievementKB int64  `mapstructure:"max_achievement_kb"` // 社区成就自定义图标体积上限（KB）
}

// RateRule 单项接口限流规则（时间窗口内允许的最大请求次数）。
type RateRule struct {
	Max       int64 `mapstructure:"max"`        // 窗口内允许的最大请求次数
	WindowSec int   `mapstructure:"window_sec"` // 限流统计窗口时长（秒）
}

// Window 返回限流规则对应的时间窗口 Duration。
func (r RateRule) Window() time.Duration {
	if r.WindowSec <= 0 {
		return time.Minute
	}
	return time.Duration(r.WindowSec) * time.Second
}

// RateLimitConfig 各高频或敏感业务接口的限流规则集合。
type RateLimitConfig struct {
	Captcha  RateRule `mapstructure:"captcha"`  // 获取图形验证码限流
	Register RateRule `mapstructure:"register"` // 用户注册限流
	Login    RateRule `mapstructure:"login"`    // 用户登录限流
	Post     RateRule `mapstructure:"post"`     // 发布主题限流
	Reply    RateRule `mapstructure:"reply"`    // 发表回复限流
	Upload   RateRule `mapstructure:"upload"`   // 帖子图片上传限流
	Avatar   RateRule `mapstructure:"avatar"`   // 自定义头像上传限流
	Cover    RateRule `mapstructure:"cover"`    // 个人封面上传限流
	Report   RateRule `mapstructure:"report"`   // 提交违规举报限流
}

// ApplyDefaults 为未显式填写的配置字段补齐合理默认值，保证旧版精简配置文件平滑兼容。
func (c *Config) ApplyDefaults() {
	if strings.TrimSpace(c.Server.Addr) == "" {
		c.Server.Addr = ":8080"
	}
	if strings.TrimSpace(c.Server.Mode) == "" {
		c.Server.Mode = "debug"
	}
	if strings.TrimSpace(c.Server.SiteName) == "" {
		c.Server.SiteName = "KuBBS 社区"
	}
	if len(c.Server.TrustedProxies) == 0 {
		c.Server.TrustedProxies = []string{"127.0.0.1", "::1"}
	}
	if c.Server.ReadHeaderTimeoutSec <= 0 {
		c.Server.ReadHeaderTimeoutSec = 10
	}
	if c.Server.ShutdownTimeoutSec <= 0 {
		c.Server.ShutdownTimeoutSec = 10
	}
	if c.Server.FlushViewsSec <= 0 {
		c.Server.FlushViewsSec = 60
	}
	if c.Server.CleanOnlineSec <= 0 {
		c.Server.CleanOnlineSec = 300
	}
	if c.Server.OnlineWindowMinutes <= 0 {
		c.Server.OnlineWindowMinutes = 15
	}
	if c.Server.ViewDedupMinutes <= 0 {
		c.Server.ViewDedupMinutes = 30
	}

	if strings.TrimSpace(c.Session.CookieName) == "" {
		c.Session.CookieName = "kubbs_sid"
	}
	if c.Session.TTLHours <= 0 {
		c.Session.TTLHours = 168
	}

	if strings.TrimSpace(c.Upload.Dir) == "" {
		c.Upload.Dir = "web/static/uploads"
	}
	if c.Upload.MaxPostImageMB <= 0 {
		c.Upload.MaxPostImageMB = 5
	}
	if c.Upload.MaxAvatarMB <= 0 {
		c.Upload.MaxAvatarMB = 2
	}
	if c.Upload.MaxCoverMB <= 0 {
		c.Upload.MaxCoverMB = 5
	}
	if c.Upload.MaxBrandKB <= 0 {
		c.Upload.MaxBrandKB = 1024
	}
	if c.Upload.MaxAchievementKB <= 0 {
		c.Upload.MaxAchievementKB = 512
	}

	applyRuleDefault := func(r *RateRule, defMax int64, defWinSec int) {
		if r.Max <= 0 {
			r.Max = defMax
		}
		if r.WindowSec <= 0 {
			r.WindowSec = defWinSec
		}
	}
	applyRuleDefault(&c.RateLimit.Captcha, 30, 60)
	applyRuleDefault(&c.RateLimit.Register, 5, 60)
	applyRuleDefault(&c.RateLimit.Login, 10, 60)
	applyRuleDefault(&c.RateLimit.Post, 3, 300)
	applyRuleDefault(&c.RateLimit.Reply, 10, 60)
	applyRuleDefault(&c.RateLimit.Upload, 20, 300)
	applyRuleDefault(&c.RateLimit.Avatar, 5, 300)
	applyRuleDefault(&c.RateLimit.Cover, 5, 300)
	applyRuleDefault(&c.RateLimit.Report, 10, 300)
}

// Load 从指定路径加载 YAML 配置、应用环境变量覆盖并补齐默认值。
func Load(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetEnvPrefix("KUBBS")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	cfg.ApplyDefaults()
	return &cfg, nil
}
