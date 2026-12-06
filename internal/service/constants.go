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

type dailyTaskSpec struct {
	Code        string
	Title       string
	Target      int
	RewardCoins int
	RewardRep   int
}

var defaultDailyTaskSpecs = []dailyTaskSpec{
	{Code: "checkin", Title: "完成今日签到", Target: 1, RewardCoins: 3, RewardRep: 1},
	{Code: "like_2", Title: "点赞 2 篇主题或回复", Target: 2, RewardCoins: 5, RewardRep: 2},
	{Code: "interact_1", Title: "发表 1 次发帖或回复", Target: 1, RewardCoins: 8, RewardRep: 2},
}
