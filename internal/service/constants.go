package service

import "time"

const (
	// 各类 Redis 缓存与去重窗口默认有效期（TTL）
	CaptchaTTL             = 5 * time.Minute     // 图形验证码单次挑战有效期
	StatsCacheTTL          = 3 * time.Minute     // 社区统计概览缓存时长
	HotThreadsCacheTTL     = 3 * time.Minute     // 全站热议主题列表缓存时长
	HotTagsCacheTTL        = 5 * time.Minute     // 热门标签列表缓存时长
	SiteConfigCacheTTL     = 10 * time.Minute    // 站点运行配置缓存时长
	FriendLinksCacheTTL    = 10 * time.Minute    // 友情链接列表缓存时长
	PostTemplatesCacheTTL  = 10 * time.Minute    // 发帖模板列表缓存时长
	ActiveAdsCacheTTL      = 10 * time.Minute    // 启用广告位缓存时长
	UserPermsCacheTTL      = 10 * time.Minute    // 用户 RBAC 权限集合缓存时长
	WeeklyTop3CacheTTL     = 10 * time.Minute    // 近 7 天活跃前 3 名榜单缓存时长
	UnreadCountCacheTTL    = time.Hour           // 用户未读通知数缓存时长
	DailyRepCounterTTL     = 36 * time.Hour      // 每日威望获取上限计数键保留时长
	CheckinBitmapRetention = 45 * 24 * time.Hour // 签到记录保留时长（用于连续签到计算）

	// 在线状态、浏览去重与登录风控默认阈值
	DefaultOnlineWindow       = 15 * time.Minute // 默认判定用户在线的活跃时间窗口
	DefaultViewDedupWindow    = 30 * time.Minute // 默认同一访问者浏览量去重时间窗口
	LoginRiskWindow           = 15 * time.Minute // 登录失败次数统计风控窗口
	SmartCaptchaFailThreshold = 2                // 智能验证码模式下触发验证码的连续失败次数阈值
	DefaultDailyRepCap        = 50               // 每日可获取威望的默认上限

	// 验证码触发时机策略枚举
	CaptchaTriggerSmart        = "smart"         // 智能触发：登录连续失败达到阈值后要求验证
	CaptchaTriggerAlways       = "always"        // 始终要求验证码
	CaptchaTriggerRegisterOnly = "register_only" // 仅注册时要求验证码

	// 验证码题型枚举
	CaptchaTypeMath     = "math"     // 算术运算题
	CaptchaTypeAlphanum = "alphanum" // 字母数字组合
	CaptchaTypeMixed    = "mixed"    // 算术与字符混合随机

	// 验证码渲染动画样式枚举
	CaptchaStyleStatic    = "static"     // 静态 PNG 图片
	CaptchaStyleScanAnim  = "scan_anim"  // 扫描线动态 GIF
	CaptchaStyleBlinkAnim = "blink_anim" // 闪烁动态 GIF
	CaptchaStyleWaveAnim  = "wave_anim"  // 波纹动态 GIF

	// 验证码配色模式枚举
	CaptchaPaletteAdaptive = "adaptive" // 跟随前端明暗主题自适应
	CaptchaPalettePaper    = "paper"    // 固定浅色纸面底色
	CaptchaPaletteObsidian = "obsidian" // 固定深色暗底色
)
