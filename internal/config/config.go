package config

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	Server    ServerConfig    `mapstructure:"server"`
	MySQL     MySQLConfig     `mapstructure:"mysql"`
	Redis     RedisConfig     `mapstructure:"redis"`
	Session   SessionConfig   `mapstructure:"session"`
	Upload    UploadConfig    `mapstructure:"upload"`
	RateLimit RateLimitConfig `mapstructure:"rate_limit"`
}

type ServerConfig struct {
	Addr                 string   `mapstructure:"addr"`
	Mode                 string   `mapstructure:"mode"`
	LogLevel             string   `mapstructure:"log_level"`
	SiteName             string   `mapstructure:"site_name"`
	TrustedProxies       []string `mapstructure:"trusted_proxies"`
	ReadHeaderTimeoutSec int      `mapstructure:"read_header_timeout_sec"`
	ShutdownTimeoutSec   int      `mapstructure:"shutdown_timeout_sec"`
	FlushViewsSec        int      `mapstructure:"flush_views_sec"`
	CleanOnlineSec       int      `mapstructure:"clean_online_sec"`
	OnlineWindowMinutes  int      `mapstructure:"online_window_minutes"`
	ViewDedupMinutes     int      `mapstructure:"view_dedup_minutes"`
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

type MySQLConfig struct {
	DSN                    string `mapstructure:"dsn"`
	MaxOpenConns           int    `mapstructure:"max_open_conns"`
	MaxIdleConns           int    `mapstructure:"max_idle_conns"`
	ConnMaxLifetimeMinutes int    `mapstructure:"conn_max_lifetime_minutes"`
	ConnMaxIdleMinutes     int    `mapstructure:"conn_max_idle_minutes"`
}

type RedisConfig struct {
	Addr         string `mapstructure:"addr"`
	Password     string `mapstructure:"password"`
	DB           int    `mapstructure:"db"`
	PoolSize     int    `mapstructure:"pool_size"`
	MinIdleConns int    `mapstructure:"min_idle_conns"`
}

type SessionConfig struct {
	CookieName   string `mapstructure:"cookie_name"`
	TTLHours     int    `mapstructure:"ttl_hours"`
	SecureCookie bool   `mapstructure:"secure_cookie"`
}

type UploadConfig struct {
	Dir              string `mapstructure:"dir"`
	MaxPostImageMB   int64  `mapstructure:"max_post_image_mb"`
	MaxAvatarMB      int64  `mapstructure:"max_avatar_mb"`
	MaxCoverMB       int64  `mapstructure:"max_cover_mb"`
	MaxBrandKB       int64  `mapstructure:"max_brand_kb"`
	MaxAchievementKB int64  `mapstructure:"max_achievement_kb"`
}

type RateRule struct {
	Max       int64 `mapstructure:"max"`
	WindowSec int   `mapstructure:"window_sec"`
}

// Window 返回限流规则对应的时间窗口 Duration。
func (r RateRule) Window() time.Duration {
	if r.WindowSec <= 0 {
		return time.Minute
	}
	return time.Duration(r.WindowSec) * time.Second
}

type RateLimitConfig struct {
	Captcha  RateRule `mapstructure:"captcha"`
	Register RateRule `mapstructure:"register"`
	Login    RateRule `mapstructure:"login"`
	Post     RateRule `mapstructure:"post"`
	Reply    RateRule `mapstructure:"reply"`
	Upload   RateRule `mapstructure:"upload"`
	Avatar   RateRule `mapstructure:"avatar"`
	Cover    RateRule `mapstructure:"cover"`
	Report   RateRule `mapstructure:"report"`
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
