package service

import "time"

const (
	// Redis 缓存与去重窗口默认 TTL
	CaptchaTTL             = 5 * time.Minute
	StatsCacheTTL          = 3 * time.Minute
	HotThreadsCacheTTL     = 3 * time.Minute
	HotTagsCacheTTL        = 5 * time.Minute
	SiteConfigCacheTTL     = 10 * time.Minute
	FriendLinksCacheTTL    = 10 * time.Minute
	PostTemplatesCacheTTL  = 10 * time.Minute
	ActiveAdsCacheTTL      = 10 * time.Minute
	UserPermsCacheTTL      = 10 * time.Minute
	WeeklyTop3CacheTTL     = 10 * time.Minute
	UnreadCountCacheTTL    = time.Hour
	DailyRepCounterTTL     = 36 * time.Hour
	CheckinBitmapRetention = 45 * 24 * time.Hour

	DefaultOnlineWindow       = 15 * time.Minute
	DefaultViewDedupWindow    = 30 * time.Minute
	LoginRiskWindow           = 15 * time.Minute
	SmartCaptchaFailThreshold = 2
	DefaultDailyRepCap        = 50

	CaptchaTriggerSmart        = "smart"
	CaptchaTriggerAlways       = "always"
	CaptchaTriggerRegisterOnly = "register_only"

	CaptchaTypeMath     = "math"
	CaptchaTypeAlphanum = "alphanum"
	CaptchaTypeMixed    = "mixed"

	CaptchaStyleStatic    = "static"
	CaptchaStyleScanAnim  = "scan_anim"
	CaptchaStyleBlinkAnim = "blink_anim"
	CaptchaStyleWaveAnim  = "wave_anim"

	CaptchaPaletteAdaptive = "adaptive"
	CaptchaPalettePaper    = "paper"
	CaptchaPaletteObsidian = "obsidian"
)
