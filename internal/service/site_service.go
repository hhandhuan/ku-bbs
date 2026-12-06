package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"kubbsv2/internal/model"
)

const siteConfigCacheKey = "kubbs:site:config"

type SiteConfig struct {
	SiteName          string `json:"site_name"`
	SiteDescription   string `json:"site_description"`
	SiteKeywords      string `json:"site_keywords"`
	SiteSince         string `json:"site_since"`
	SiteAnnouncement  string `json:"site_announcement"`
	AllowRegister     bool   `json:"allow_register"`
	RequireInviteCode bool   `json:"require_invite_code"`

	// 新成员默认资料与初始资产
	RegisterCoins        int    `json:"register_coins"`
	RegisterReputation   int    `json:"register_reputation"`
	DefaultRoleTitle     string `json:"default_role_title"`
	DefaultUserBio       string `json:"default_user_bio"`
	DefaultUserSignature string `json:"default_user_signature"`

	// 铜币激励与装扮费用
	PostCoins         int `json:"post_coins"`
	ReplyCoins        int `json:"reply_coins"`
	CheckinCoins      int `json:"checkin_coins"`
	Streak7Bonus      int `json:"streak_7_bonus"`
	AvatarUploadCoins int `json:"avatar_upload_coins"`
	CoverUploadCoins  int `json:"cover_upload_coins"`

	// 威望成长与问答采纳激励
	DailyRepCap       int `json:"daily_rep_cap"`
	PostRep           int `json:"post_rep"`
	ReplyRep          int `json:"reply_rep"`
	LikeRep           int `json:"like_rep"`
	CheckinRep        int `json:"checkin_rep"`
	DigestRep         int `json:"digest_rep"`
	AcceptAnswerCoins int `json:"accept_answer_coins"`
	AcceptAnswerRep   int `json:"accept_answer_rep"`
	BountyAcceptRep   int `json:"bounty_accept_rep"`

	// 热门主题判定阈值
	HotRepliesThreshold int `json:"hot_replies_threshold"`
	HotViewsThreshold   int `json:"hot_views_threshold"`

	SensitiveMode     string  `json:"sensitive_mode"`
	SensitiveWords    string  `json:"sensitive_words"`
	CaptchaTrigger    string  `json:"captcha_trigger"`
	CaptchaType       string  `json:"captcha_type"`
	CaptchaStyle      string  `json:"captcha_style"`
	CaptchaNoiseLevel int     `json:"captcha_noise_level"`
	CaptchaPalette    string  `json:"captcha_palette"`
	CaptchaLength     int     `json:"captcha_length"`
	CaptchaSpeed      float64 `json:"captcha_speed"`
	ThemePalette      string  `json:"theme_palette"`
	DefaultTheme      string  `json:"default_theme"`
	PageSize       int    `json:"page_size"`
	SiteLogo       string `json:"site_logo"`
	SiteFavicon    string `json:"site_favicon"`
	ICPNumber      string `json:"icp_number"`
	CustomHeadHTML string `json:"custom_head_html"`
	FooterText     string `json:"footer_text"`
}

// SafePageSize 返回合法的每页主题条数配置，非法值回退为 20。
func (c SiteConfig) SafePageSize() int {
	switch c.PageSize {
	case 10, 15, 20, 30:
		return c.PageSize
	default:
		return 20
	}
}

// normalizeDefaultTheme 规范化默认外观模式，仅允许 dark 或 light。
func normalizeDefaultTheme(t string) string {
	if strings.TrimSpace(t) == "dark" {
		return "dark"
	}
	return "light"
}

// normalizePageSize 规范化分页大小，仅允许预设档位，默认返回 20。
func normalizePageSize(n int) int {
	switch n {
	case 10, 15, 20, 30:
		return n
	default:
		return 20
	}
}

// EffectiveLogo 返回生效的站点 Logo 路径，未配置时回退为默认图标。
func (c SiteConfig) EffectiveLogo() string {
	if strings.TrimSpace(c.SiteLogo) != "" {
		return c.SiteLogo
	}
	return model.DefaultSiteIcons[0].Path
}

// EffectiveFavicon 返回生效的站点 Favicon 路径，未配置时复用站点 Logo。
func (c SiteConfig) EffectiveFavicon() string {
	if strings.TrimSpace(c.SiteFavicon) != "" {
		return c.SiteFavicon
	}
	return c.EffectiveLogo()
}

// sanitizeSiteIconPath 校验并清洗站点图标路径，仅放行站内允许的静态资源目录。
func sanitizeSiteIconPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "/static/icons/") || strings.HasPrefix(p, "/static/uploads/site/") {
		return p
	}
	return ""
}

// normalizeThemePalette 规范化站点配色主题名称，非法值回退为 warm-teal。
func normalizeThemePalette(p string) string {
	switch strings.TrimSpace(p) {
	case "modern-blue", "modern-indigo", "classic", "warm-teal":
		return strings.TrimSpace(p)
	default:
		return "warm-teal"
	}
}

func normalizeCaptchaTrigger(v string) string {
	switch strings.TrimSpace(v) {
	case CaptchaTriggerAlways, CaptchaTriggerRegisterOnly, CaptchaTriggerSmart:
		return strings.TrimSpace(v)
	default:
		return CaptchaTriggerSmart
	}
}

func normalizeCaptchaType(v string) string {
	switch strings.TrimSpace(v) {
	case CaptchaTypeMath, CaptchaTypeAlphanum, CaptchaTypeMixed:
		return strings.TrimSpace(v)
	default:
		return CaptchaTypeAlphanum
	}
}

func normalizeCaptchaStyle(v string) string {
	switch strings.TrimSpace(v) {
	case CaptchaStyleStatic, CaptchaStyleScanAnim, CaptchaStyleBlinkAnim, CaptchaStyleWaveAnim:
		return strings.TrimSpace(v)
	default:
		return CaptchaStyleScanAnim
	}
}

func normalizeCaptchaNoiseLevel(n int) int {
	if n >= 1 && n <= 4 {
		return n
	}
	return 2
}

func normalizeCaptchaPalette(v string) string {
	switch strings.TrimSpace(v) {
	case CaptchaPalettePaper, CaptchaPaletteObsidian, CaptchaPaletteAdaptive:
		return strings.TrimSpace(v)
	default:
		return CaptchaPaletteAdaptive
	}
}

func normalizeCaptchaLength(n int) int {
	if n == 5 {
		return 5
	}
	return 4
}

func normalizeCaptchaSpeed(f float64) float64 {
	if f < 0.5 || f > 1.8 {
		return 1.0
	}
	return float64(int(f*10+0.5)) / 10
}

func (c *SiteConfig) normalizeCaptchaFields() {
	c.CaptchaTrigger = normalizeCaptchaTrigger(c.CaptchaTrigger)
	c.CaptchaType = normalizeCaptchaType(c.CaptchaType)
	c.CaptchaStyle = normalizeCaptchaStyle(c.CaptchaStyle)
	c.CaptchaNoiseLevel = normalizeCaptchaNoiseLevel(c.CaptchaNoiseLevel)
	c.CaptchaPalette = normalizeCaptchaPalette(c.CaptchaPalette)
	c.CaptchaLength = normalizeCaptchaLength(c.CaptchaLength)
	c.CaptchaSpeed = normalizeCaptchaSpeed(c.CaptchaSpeed)
}

// SecuritySettingsInput 封装管理后台安全风控与人机验证码配置的保存入参。
type SecuritySettingsInput struct {
	AllowRegister     bool    `json:"allow_register"`
	RequireInviteCode bool    `json:"require_invite_code"`
	SensitiveMode     string  `json:"sensitive_mode"`
	SensitiveWords    string  `json:"sensitive_words"`
	CaptchaTrigger    string  `json:"captcha_trigger"`
	CaptchaType       string  `json:"captcha_type"`
	CaptchaStyle      string  `json:"captcha_style"`
	CaptchaNoiseLevel int     `json:"captcha_noise_level"`
	CaptchaPalette    string  `json:"captcha_palette"`
	CaptchaLength     int     `json:"captcha_length"`
	CaptchaSpeed      float64 `json:"captcha_speed"`
}

// DefaultSiteConfig 构造包含默认站点信息、新成员初始资产、经济与威望参数及外观选项的站点配置。
func DefaultSiteConfig(fallbackName string) SiteConfig {
	if fallbackName == "" {
		fallbackName = "KuBBS 社区"
	}
	return SiteConfig{
		SiteName:             fallbackName,
		SiteDescription:      "没有算法信息流，回归按版块与时间线阅读的纯粹中文社区。",
		SiteKeywords:         "社区,论坛,讨论,分享",
		SiteSince:            "Est. 2026",
		AllowRegister:        true,
		RegisterCoins:        80,
		RegisterReputation:   5,
		DefaultRoleTitle:     "注册会员",
		DefaultUserBio:       "这位坛友很低调，还没有填写个人简介。",
		DefaultUserSignature: "Sent from " + fallbackName,
		PostCoins:            10,
		ReplyCoins:           2,
		CheckinCoins:         5,
		Streak7Bonus:         20,
		AvatarUploadCoins:    20,
		CoverUploadCoins:     30,
		DailyRepCap:          DefaultDailyRepCap,
		PostRep:              3,
		ReplyRep:             1,
		LikeRep:              2,
		CheckinRep:           1,
		DigestRep:            20,
		AcceptAnswerCoins:    10,
		AcceptAnswerRep:      10,
		BountyAcceptRep:      15,
		HotRepliesThreshold:  10,
		HotViewsThreshold:    100,
		SensitiveMode:        "block",
		CaptchaTrigger:       CaptchaTriggerSmart,
		CaptchaType:          CaptchaTypeAlphanum,
		CaptchaStyle:         CaptchaStyleScanAnim,
		CaptchaNoiseLevel:    2,
		CaptchaPalette:       CaptchaPaletteAdaptive,
		CaptchaLength:        4,
		CaptchaSpeed:         1.0,
		ThemePalette:         "warm-teal",
		DefaultTheme:         "light",
		PageSize:             20,
		FooterText:           fallbackName + " · 回归纯粹交流的中文社区",
	}
}

type SiteService struct {
	db           *gorm.DB
	rdb          *redis.Client
	rbac         *RBACService
	fallbackName string
}

// NewSiteService 创建站点配置、举报处理、等级与友链管理服务实例。
func NewSiteService(db *gorm.DB, rdb *redis.Client, rbac *RBACService, fallbackName string) *SiteService {
	return &SiteService{
		db:           db,
		rdb:          rdb,
		rbac:         rbac,
		fallbackName: fallbackName,
	}
}

// GetConfig 读取当前站点配置，优先命中 Redis 缓存，未命中时从数据库合并默认值并回填缓存。
func (s *SiteService) GetConfig(ctx context.Context) SiteConfig {
	cfg := DefaultSiteConfig(s.fallbackName)
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, siteConfigCacheKey).Bytes(); err == nil {
			if json.Unmarshal(raw, &cfg) == nil && cfg.SiteName != "" {
				cfg.normalizeCaptchaFields()
				return cfg
			}
		}
	}

	var rows []model.SiteSetting
	if s.db != nil {
		_ = s.db.WithContext(ctx).Find(&rows).Error
	}
	m := make(map[string]string, len(rows))
	for _, r := range rows {
		m[r.KeyName] = r.Val
	}
	if v := strings.TrimSpace(m["site_name"]); v != "" {
		cfg.SiteName = v
		cfg.DefaultUserSignature = "Sent from " + cfg.SiteName
	}
	if v, ok := m["site_description"]; ok {
		cfg.SiteDescription = strings.TrimSpace(v)
	}
	if v, ok := m["site_keywords"]; ok {
		cfg.SiteKeywords = strings.TrimSpace(v)
	}
	if v, ok := m["site_since"]; ok {
		cfg.SiteSince = strings.TrimSpace(v)
	}
	cfg.SiteAnnouncement = strings.TrimSpace(m["site_announcement"])
	if v, ok := m["allow_register"]; ok {
		cfg.AllowRegister = v != "0" && !strings.EqualFold(v, "false")
	}
	cfg.RequireInviteCode = m["require_invite_code"] == "1" || strings.EqualFold(m["require_invite_code"], "true")

	if v, err := strconv.Atoi(m["register_coins"]); err == nil && v >= 0 && v <= 5000 {
		cfg.RegisterCoins = v
	}
	if v, err := strconv.Atoi(m["register_reputation"]); err == nil && v >= 0 && v <= 500 {
		cfg.RegisterReputation = v
	}
	if v := strings.TrimSpace(m["default_role_title"]); v != "" {
		cfg.DefaultRoleTitle = v
	}
	if v, ok := m["default_user_bio"]; ok {
		cfg.DefaultUserBio = strings.TrimSpace(v)
	}
	if v, ok := m["default_user_signature"]; ok {
		cfg.DefaultUserSignature = strings.TrimSpace(v)
	}

	if v, err := strconv.Atoi(m["post_coins"]); err == nil && v >= 0 && v <= 500 {
		cfg.PostCoins = v
	}
	if v, err := strconv.Atoi(m["reply_coins"]); err == nil && v >= 0 && v <= 200 {
		cfg.ReplyCoins = v
	}
	if v, err := strconv.Atoi(m["checkin_coins"]); err == nil && v >= 0 && v <= 200 {
		cfg.CheckinCoins = v
	}
	if v, err := strconv.Atoi(m["streak_7_bonus"]); err == nil && v >= 0 && v <= 500 {
		cfg.Streak7Bonus = v
	}
	if v, err := strconv.Atoi(m["daily_rep_cap"]); err == nil && v >= 1 && v <= 1000 {
		cfg.DailyRepCap = v
	}
	if v, err := strconv.Atoi(m["post_rep"]); err == nil && v >= 0 && v <= 100 {
		cfg.PostRep = v
	}
	if v, err := strconv.Atoi(m["reply_rep"]); err == nil && v >= 0 && v <= 50 {
		cfg.ReplyRep = v
	}
	if v, err := strconv.Atoi(m["like_rep"]); err == nil && v >= 0 && v <= 50 {
		cfg.LikeRep = v
	}
	if v, err := strconv.Atoi(m["checkin_rep"]); err == nil && v >= 0 && v <= 50 {
		cfg.CheckinRep = v
	}
	if v, err := strconv.Atoi(m["digest_rep"]); err == nil && v >= 0 && v <= 200 {
		cfg.DigestRep = v
	}
	if v, err := strconv.Atoi(m["accept_answer_coins"]); err == nil && v >= 0 && v <= 500 {
		cfg.AcceptAnswerCoins = v
	}
	if v, err := strconv.Atoi(m["accept_answer_rep"]); err == nil && v >= 0 && v <= 200 {
		cfg.AcceptAnswerRep = v
	}
	if v, err := strconv.Atoi(m["bounty_accept_rep"]); err == nil && v >= 0 && v <= 200 {
		cfg.BountyAcceptRep = v
	}
	if v, err := strconv.Atoi(m["hot_replies_threshold"]); err == nil && v >= 1 && v <= 10000 {
		cfg.HotRepliesThreshold = v
	}
	if v, err := strconv.Atoi(m["hot_views_threshold"]); err == nil && v >= 1 && v <= 1000000 {
		cfg.HotViewsThreshold = v
	}

	if m["sensitive_mode"] == "mask" {
		cfg.SensitiveMode = "mask"
	} else {
		cfg.SensitiveMode = "block"
	}
	cfg.SensitiveWords = m["sensitive_words"]
	if v, ok := m["captcha_trigger"]; ok {
		cfg.CaptchaTrigger = normalizeCaptchaTrigger(v)
	}
	if v, ok := m["captcha_type"]; ok {
		cfg.CaptchaType = normalizeCaptchaType(v)
	}
	if v, ok := m["captcha_style"]; ok {
		cfg.CaptchaStyle = normalizeCaptchaStyle(v)
	}
	if v, err := strconv.Atoi(m["captcha_noise_level"]); err == nil {
		cfg.CaptchaNoiseLevel = normalizeCaptchaNoiseLevel(v)
	}
	if v, ok := m["captcha_palette"]; ok {
		cfg.CaptchaPalette = normalizeCaptchaPalette(v)
	}
	if v, err := strconv.Atoi(m["captcha_length"]); err == nil {
		cfg.CaptchaLength = normalizeCaptchaLength(v)
	}
	if v, err := strconv.ParseFloat(m["captcha_speed"], 64); err == nil {
		cfg.CaptchaSpeed = normalizeCaptchaSpeed(v)
	}
	cfg.normalizeCaptchaFields()
	if v, err := strconv.Atoi(m["avatar_upload_coins"]); err == nil && v >= 0 && v <= 5000 {
		cfg.AvatarUploadCoins = v
	}
	if v, err := strconv.Atoi(m["cover_upload_coins"]); err == nil && v >= 0 && v <= 5000 {
		cfg.CoverUploadCoins = v
	}
	if v, ok := m["theme_palette"]; ok {
		cfg.ThemePalette = normalizeThemePalette(v)
	}
	if v, ok := m["default_theme"]; ok {
		cfg.DefaultTheme = normalizeDefaultTheme(v)
	}
	if v, err := strconv.Atoi(m["page_size"]); err == nil {
		cfg.PageSize = normalizePageSize(v)
	}
	if v, ok := m["site_logo"]; ok {
		cfg.SiteLogo = sanitizeSiteIconPath(v)
	}
	if v, ok := m["site_favicon"]; ok {
		cfg.SiteFavicon = sanitizeSiteIconPath(v)
	}
	if v, ok := m["icp_number"]; ok {
		cfg.ICPNumber = strings.TrimSpace(v)
	}
	if v, ok := m["custom_head_html"]; ok {
		cfg.CustomHeadHTML = strings.TrimSpace(v)
	}
	if v, ok := m["footer_text"]; ok {
		cfg.FooterText = strings.TrimSpace(v)
	}

	if s.rdb != nil {
		if data, err := json.Marshal(cfg); err == nil {
			_ = s.rdb.Set(ctx, siteConfigCacheKey, data, SiteConfigCacheTTL).Err()
		}
	}
	return cfg
}

// SaveConfig 校验并在事务内持久化完整站点配置，随后清除配置缓存并记录审计日志。
func (s *SiteService) SaveConfig(ctx context.Context, operator *model.User, cfg SiteConfig, ip string) error {
	cfg.SiteName = strings.TrimSpace(cfg.SiteName)
	if cfg.SiteName == "" {
		return fmt.Errorf("%w: 站点名称不能为空", ErrInvalidInput)
	}
	if cfg.RegisterCoins < 0 || cfg.RegisterCoins > 5000 || cfg.RegisterReputation < 0 || cfg.RegisterReputation > 500 ||
		cfg.PostCoins < 0 || cfg.PostCoins > 500 || cfg.ReplyCoins < 0 || cfg.ReplyCoins > 200 ||
		cfg.CheckinCoins < 0 || cfg.CheckinCoins > 200 || cfg.Streak7Bonus < 0 || cfg.Streak7Bonus > 500 ||
		cfg.AvatarUploadCoins < 0 || cfg.AvatarUploadCoins > 5000 ||
		cfg.CoverUploadCoins < 0 || cfg.CoverUploadCoins > 5000 ||
		cfg.PostRep < 0 || cfg.PostRep > 100 || cfg.ReplyRep < 0 || cfg.ReplyRep > 50 ||
		cfg.LikeRep < 0 || cfg.LikeRep > 50 || cfg.CheckinRep < 0 || cfg.CheckinRep > 50 ||
		cfg.DigestRep < 0 || cfg.DigestRep > 200 ||
		cfg.AcceptAnswerCoins < 0 || cfg.AcceptAnswerCoins > 500 ||
		cfg.AcceptAnswerRep < 0 || cfg.AcceptAnswerRep > 200 ||
		cfg.BountyAcceptRep < 0 || cfg.BountyAcceptRep > 200 {
		return fmt.Errorf("%w: 铜币或威望激励配置超出合理范围", ErrInvalidInput)
	}
	if cfg.DailyRepCap <= 0 {
		cfg.DailyRepCap = DefaultDailyRepCap
	} else if cfg.DailyRepCap > 1000 {
		return fmt.Errorf("%w: 每日威望上限不能超过 1000", ErrInvalidInput)
	}
	if cfg.HotRepliesThreshold <= 0 {
		cfg.HotRepliesThreshold = 10
	}
	if cfg.HotViewsThreshold <= 0 {
		cfg.HotViewsThreshold = 100
	}
	cfg.DefaultRoleTitle = strings.TrimSpace(cfg.DefaultRoleTitle)
	if cfg.DefaultRoleTitle == "" {
		cfg.DefaultRoleTitle = "注册会员"
	} else if len([]rune(cfg.DefaultRoleTitle)) > 16 {
		cfg.DefaultRoleTitle = string([]rune(cfg.DefaultRoleTitle)[:16])
	}
	cfg.DefaultUserBio = strings.TrimSpace(cfg.DefaultUserBio)
	cfg.DefaultUserSignature = strings.TrimSpace(cfg.DefaultUserSignature)

	if cfg.SensitiveMode != "mask" {
		cfg.SensitiveMode = "block"
	}
	cfg.normalizeCaptchaFields()
	cfg.SiteAnnouncement = strings.TrimSpace(strings.ReplaceAll(cfg.SiteAnnouncement, "\r\n", "\n"))
	cfg.SensitiveWords = strings.TrimSpace(strings.ReplaceAll(cfg.SensitiveWords, "\r\n", "\n"))
	cfg.FooterText = strings.TrimSpace(cfg.FooterText)

	allowRegVal := "0"
	if cfg.AllowRegister {
		allowRegVal = "1"
	}
	invVal := "0"
	if cfg.RequireInviteCode {
		invVal = "1"
	}
	pairs := map[string]string{
		"site_name":              cfg.SiteName,
		"site_description":       strings.TrimSpace(cfg.SiteDescription),
		"site_keywords":          strings.TrimSpace(cfg.SiteKeywords),
		"site_since":             strings.TrimSpace(cfg.SiteSince),
		"site_announcement":      cfg.SiteAnnouncement,
		"allow_register":         allowRegVal,
		"require_invite_code":    invVal,
		"register_coins":         strconv.Itoa(cfg.RegisterCoins),
		"register_reputation":    strconv.Itoa(cfg.RegisterReputation),
		"default_role_title":     cfg.DefaultRoleTitle,
		"default_user_bio":       cfg.DefaultUserBio,
		"default_user_signature": cfg.DefaultUserSignature,
		"post_coins":             strconv.Itoa(cfg.PostCoins),
		"reply_coins":            strconv.Itoa(cfg.ReplyCoins),
		"checkin_coins":          strconv.Itoa(cfg.CheckinCoins),
		"streak_7_bonus":         strconv.Itoa(cfg.Streak7Bonus),
		"avatar_upload_coins":    strconv.Itoa(cfg.AvatarUploadCoins),
		"cover_upload_coins":     strconv.Itoa(cfg.CoverUploadCoins),
		"daily_rep_cap":          strconv.Itoa(cfg.DailyRepCap),
		"post_rep":               strconv.Itoa(cfg.PostRep),
		"reply_rep":              strconv.Itoa(cfg.ReplyRep),
		"like_rep":               strconv.Itoa(cfg.LikeRep),
		"checkin_rep":            strconv.Itoa(cfg.CheckinRep),
		"digest_rep":             strconv.Itoa(cfg.DigestRep),
		"accept_answer_coins":    strconv.Itoa(cfg.AcceptAnswerCoins),
		"accept_answer_rep":      strconv.Itoa(cfg.AcceptAnswerRep),
		"bounty_accept_rep":      strconv.Itoa(cfg.BountyAcceptRep),
		"hot_replies_threshold":  strconv.Itoa(cfg.HotRepliesThreshold),
		"hot_views_threshold":    strconv.Itoa(cfg.HotViewsThreshold),
		"sensitive_mode":         cfg.SensitiveMode,
		"sensitive_words":        cfg.SensitiveWords,
		"captcha_trigger":        cfg.CaptchaTrigger,
		"captcha_type":           cfg.CaptchaType,
		"captcha_style":          cfg.CaptchaStyle,
		"captcha_noise_level":    strconv.Itoa(cfg.CaptchaNoiseLevel),
		"captcha_palette":        cfg.CaptchaPalette,
		"captcha_length":         strconv.Itoa(cfg.CaptchaLength),
		"captcha_speed":          strconv.FormatFloat(cfg.CaptchaSpeed, 'f', 1, 64),
		"theme_palette":          normalizeThemePalette(cfg.ThemePalette),
		"default_theme":          normalizeDefaultTheme(cfg.DefaultTheme),
		"page_size":              strconv.Itoa(normalizePageSize(cfg.PageSize)),
		"site_logo":              sanitizeSiteIconPath(cfg.SiteLogo),
		"site_favicon":           sanitizeSiteIconPath(cfg.SiteFavicon),
		"icp_number":             strings.TrimSpace(cfg.ICPNumber),
		"custom_head_html":       strings.TrimSpace(cfg.CustomHeadHTML),
		"footer_text":            cfg.FooterText,
	}

	now := time.Now()
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for k, v := range pairs {
			row := model.SiteSetting{KeyName: k, Val: v, UpdatedAt: now}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "key_name"}},
				DoUpdates: clause.AssignmentColumns([]string{"val", "updated_at"}),
			}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, siteConfigCacheKey).Err()
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "site.settings.update", "site", nil,
			fmt.Sprintf("更新站点设置（邀请码注册:%v 发帖+%d 回复+%d 签到+%d 风控:%s）",
				cfg.RequireInviteCode, cfg.PostCoins, cfg.ReplyCoins, cfg.CheckinCoins, cfg.SensitiveMode), ip)
	}
	return nil
}

// SaveSiteSettings 在保留安全风控配置的前提下更新站点基础信息、新成员默认资料、铜币威望规则与外观设置。
func (s *SiteService) SaveSiteSettings(ctx context.Context, operator *model.User, cfg SiteConfig, ip string) error {
	cur := s.GetConfig(ctx)
	cur.SiteName = cfg.SiteName
	cur.SiteDescription = cfg.SiteDescription
	cur.SiteKeywords = cfg.SiteKeywords
	cur.SiteSince = cfg.SiteSince
	cur.SiteAnnouncement = cfg.SiteAnnouncement
	cur.RegisterCoins = cfg.RegisterCoins
	cur.RegisterReputation = cfg.RegisterReputation
	cur.DefaultRoleTitle = cfg.DefaultRoleTitle
	cur.DefaultUserBio = cfg.DefaultUserBio
	cur.DefaultUserSignature = cfg.DefaultUserSignature
	cur.PostCoins = cfg.PostCoins
	cur.ReplyCoins = cfg.ReplyCoins
	cur.CheckinCoins = cfg.CheckinCoins
	cur.Streak7Bonus = cfg.Streak7Bonus
	cur.AvatarUploadCoins = cfg.AvatarUploadCoins
	cur.CoverUploadCoins = cfg.CoverUploadCoins
	cur.DailyRepCap = cfg.DailyRepCap
	cur.PostRep = cfg.PostRep
	cur.ReplyRep = cfg.ReplyRep
	cur.LikeRep = cfg.LikeRep
	cur.CheckinRep = cfg.CheckinRep
	cur.DigestRep = cfg.DigestRep
	cur.AcceptAnswerCoins = cfg.AcceptAnswerCoins
	cur.AcceptAnswerRep = cfg.AcceptAnswerRep
	cur.BountyAcceptRep = cfg.BountyAcceptRep
	cur.HotRepliesThreshold = cfg.HotRepliesThreshold
	cur.HotViewsThreshold = cfg.HotViewsThreshold
	cur.ThemePalette = normalizeThemePalette(cfg.ThemePalette)
	cur.DefaultTheme = normalizeDefaultTheme(cfg.DefaultTheme)
	cur.PageSize = normalizePageSize(cfg.PageSize)
	cur.SiteLogo = sanitizeSiteIconPath(cfg.SiteLogo)
	cur.SiteFavicon = sanitizeSiteIconPath(cfg.SiteFavicon)
	cur.ICPNumber = cfg.ICPNumber
	cur.CustomHeadHTML = cfg.CustomHeadHTML
	cur.FooterText = cfg.FooterText
	return s.SaveConfig(ctx, operator, cur, ip)
}

// SaveSecuritySettings 更新注册开关、邀请码策略、人机验证码引擎及敏感词风控配置。
func (s *SiteService) SaveSecuritySettings(ctx context.Context, operator *model.User, in SecuritySettingsInput, ip string) error {
	cur := s.GetConfig(ctx)
	cur.AllowRegister = in.AllowRegister
	cur.RequireInviteCode = in.RequireInviteCode
	cur.SensitiveMode = in.SensitiveMode
	cur.SensitiveWords = in.SensitiveWords
	cur.CaptchaTrigger = normalizeCaptchaTrigger(in.CaptchaTrigger)
	cur.CaptchaType = normalizeCaptchaType(in.CaptchaType)
	cur.CaptchaStyle = normalizeCaptchaStyle(in.CaptchaStyle)
	cur.CaptchaNoiseLevel = normalizeCaptchaNoiseLevel(in.CaptchaNoiseLevel)
	cur.CaptchaPalette = normalizeCaptchaPalette(in.CaptchaPalette)
	cur.CaptchaLength = normalizeCaptchaLength(in.CaptchaLength)
	cur.CaptchaSpeed = normalizeCaptchaSpeed(in.CaptchaSpeed)
	return s.SaveConfig(ctx, operator, cur, ip)
}

// FilterSensitive 依据当前站点敏感词配置对文本执行拦截校验或脱敏替换。
func (s *SiteService) FilterSensitive(ctx context.Context, text string) (string, error) {
	if s == nil || strings.TrimSpace(text) == "" {
		return text, nil
	}
	cfg := s.GetConfig(ctx)
	return applySensitiveFilter(text, cfg.SensitiveWords, cfg.SensitiveMode)
}

type compiledSensitiveRule struct {
	re   *regexp.Regexp
	mask string
}

type sensitiveMatcherCache struct {
	mu       sync.RWMutex
	raw      string
	hasEntry bool
	blockRe  *regexp.Regexp
	rules    []compiledSensitiveRule
}

var globalSensitiveCache sensitiveMatcherCache

// getCompiledSensitive 解析或命中内存缓存返回预编译的敏感词联合拦截正则与逐词脱敏规则。
func getCompiledSensitive(wordsRaw string) (*regexp.Regexp, []compiledSensitiveRule) {
	globalSensitiveCache.mu.RLock()
	if globalSensitiveCache.hasEntry && globalSensitiveCache.raw == wordsRaw {
		blockRe, rules := globalSensitiveCache.blockRe, globalSensitiveCache.rules
		globalSensitiveCache.mu.RUnlock()
		return blockRe, rules
	}
	globalSensitiveCache.mu.RUnlock()

	lines := strings.Split(strings.ReplaceAll(wordsRaw, "\r\n", "\n"), "\n")
	escaped := make([]string, 0, len(lines))
	rules := make([]compiledSensitiveRule, 0, len(lines))
	seen := make(map[string]bool, len(lines))

	for _, line := range lines {
		for _, part := range strings.Split(line, ",") {
			w := strings.TrimSpace(part)
			lower := strings.ToLower(w)
			if w == "" || seen[lower] {
				continue
			}
			seen[lower] = true
			quoted := regexp.QuoteMeta(w)
			re, err := regexp.Compile("(?i)" + quoted)
			if err != nil {
				continue
			}
			escaped = append(escaped, quoted)
			rules = append(rules, compiledSensitiveRule{
				re:   re,
				mask: strings.Repeat("*", len([]rune(w))),
			})
		}
	}

	var blockRe *regexp.Regexp
	if len(escaped) > 0 {
		blockRe, _ = regexp.Compile("(?i)(?:" + strings.Join(escaped, "|") + ")")
	}

	globalSensitiveCache.mu.Lock()
	globalSensitiveCache.raw = wordsRaw
	globalSensitiveCache.hasEntry = true
	globalSensitiveCache.blockRe = blockRe
	globalSensitiveCache.rules = rules
	globalSensitiveCache.mu.Unlock()
	return blockRe, rules
}

// applySensitiveFilter 使用预编译缓存的敏感词正则按拦截或掩码模式对文本执行大小写不敏感匹配处理。
func applySensitiveFilter(text, wordsRaw, mode string) (string, error) {
	if strings.TrimSpace(wordsRaw) == "" || strings.TrimSpace(text) == "" {
		return text, nil
	}
	blockRe, rules := getCompiledSensitive(wordsRaw)
	if len(rules) == 0 {
		return text, nil
	}
	if mode != "mask" {
		if blockRe != nil && blockRe.MatchString(text) {
			return "", fmt.Errorf("%w: 内容包含社区敏感词，请修改后再提交", ErrInvalidInput)
		}
		return text, nil
	}

	result := text
	for _, r := range rules {
		result = r.re.ReplaceAllString(result, r.mask)
	}
	return result, nil
}

// ---------- Custom Avatar Upload (Coin-gated with Level Discount, Immediate Apply) ----------

// SubmitCustomAvatar 在事务内按用户等级折扣扣除铜币并立即应用新的自定义头像。
func (s *SiteService) SubmitCustomAvatar(ctx context.Context, userID uint64, avatarURL string) (coinsSpent int, balance uint, err error) {
	baseCost := s.GetConfig(ctx).AvatarUploadCoins
	now := time.Now()

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u model.User
		if err := tx.Select("coins, reputation").First(&u, userID).Error; err != nil {
			return err
		}
		lv := model.LevelForReputation(u.Reputation)
		cost := model.EffectiveUploadCost(baseCost, lv.AvatarDiscount)

		if cost > 0 {
			reason := "上传自定义头像消耗铜币"
			if cost < baseCost {
				reason = fmt.Sprintf("上传自定义头像（LV%d 折扣价）", lv.Level)
			}
			var txErr error
			balance, txErr = adjustCoinsTx(tx, userID, -cost, "avatar_upload", nil, reason, now)
			if txErr != nil {
				return txErr
			}
			coinsSpent = cost
		} else {
			balance = u.Coins
		}

		return tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"avatar":     avatarURL,
			"updated_at": now,
		}).Error
	})
	return
}

// ---------- Custom Profile Cover Upload (Coin-gated with Level Discount, Immediate Apply) ----------

// SubmitCustomCover 在事务内按用户等级折扣扣除铜币并立即应用新的个人主页封面与纵向位置。
func (s *SiteService) SubmitCustomCover(ctx context.Context, userID uint64, coverURL string, posY int) (coinsSpent int, balance uint, err error) {
	if posY < 0 {
		posY = 0
	} else if posY > 100 {
		posY = 100
	}
	baseCost := s.GetConfig(ctx).CoverUploadCoins
	now := time.Now()

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u model.User
		if err := tx.Select("coins, reputation").First(&u, userID).Error; err != nil {
			return err
		}
		lv := model.LevelForReputation(u.Reputation)
		cost := model.EffectiveUploadCost(baseCost, lv.CoverDiscount)

		if cost > 0 {
			reason := "上传自定义主页封面消耗铜币"
			if cost < baseCost {
				reason = fmt.Sprintf("上传自定义主页封面（LV%d 折扣价）", lv.Level)
			}
			var txErr error
			balance, txErr = adjustCoinsTx(tx, userID, -cost, "cover_upload", nil, reason, now)
			if txErr != nil {
				return txErr
			}
			coinsSpent = cost
		} else {
			balance = u.Coins
		}

		return tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"cover":       coverURL,
			"cover_pos_y": posY,
			"updated_at":  now,
		}).Error
	})
	return
}

// ---------- Friend Links ----------

const friendLinksCacheKey = "kubbs:friend_links"

// ListActiveFriendLinks 查询已启用的友情链接列表，优先读取并回填 Redis 缓存。
func (s *SiteService) ListActiveFriendLinks(ctx context.Context) []model.FriendLink {
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, friendLinksCacheKey).Bytes(); err == nil {
			var cached []model.FriendLink
			if json.Unmarshal(raw, &cached) == nil {
				return cached
			}
		}
	}
	var links []model.FriendLink
	if s.db != nil {
		_ = s.db.WithContext(ctx).Where("is_active = 1").Order("sort_order ASC, id ASC").Find(&links).Error
	}
	if s.rdb != nil {
		if data, err := json.Marshal(links); err == nil {
			_ = s.rdb.Set(ctx, friendLinksCacheKey, data, FriendLinksCacheTTL).Err()
		}
	}
	return links
}

// ListAllFriendLinks 按排序权重和 ID 升序查询全部友情链接用于后台管理。
func (s *SiteService) ListAllFriendLinks(ctx context.Context) []model.FriendLink {
	var links []model.FriendLink
	_ = s.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&links).Error
	return links
}

// SaveFriendLink 校验并新增或更新友情链接，同时清除友链缓存并记录审计日志。
func (s *SiteService) SaveFriendLink(ctx context.Context, operator *model.User, id uint64, name, rawURL, desc string, sortOrder int, isActive bool, ip string) error {
	name = strings.TrimSpace(name)
	rawURL = strings.TrimSpace(rawURL)
	desc = strings.TrimSpace(desc)
	if name == "" || rawURL == "" {
		return fmt.Errorf("%w: 友链名称和链接地址不能为空", ErrInvalidInput)
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return fmt.Errorf("%w: 友链地址必须以 http:// 或 https:// 开头", ErrInvalidInput)
	}
	now := time.Now()
	if id == 0 {
		fl := model.FriendLink{
			Name:        name,
			URL:         rawURL,
			Description: desc,
			SortOrder:   sortOrder,
			IsActive:    isActive,
			CreatedAt:   now,
		}
		if err := s.db.WithContext(ctx).Create(&fl).Error; err != nil {
			return err
		}
		id = fl.ID
	} else {
		if err := s.db.WithContext(ctx).Model(&model.FriendLink{}).Where("id = ?", id).Updates(map[string]any{
			"name":        name,
			"url":         rawURL,
			"description": desc,
			"sort_order":  sortOrder,
			"is_active":   isActive,
		}).Error; err != nil {
			return err
		}
	}
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, friendLinksCacheKey).Err()
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "friend_link.save", "friend_link", &id,
			fmt.Sprintf("保存友情链接「%s」(%s)", name, rawURL), ip)
	}
	return nil
}

// DeleteFriendLink 删除指定友情链接，清除友链缓存并记录审计日志。
func (s *SiteService) DeleteFriendLink(ctx context.Context, operator *model.User, id uint64, ip string) error {
	var fl model.FriendLink
	if err := s.db.WithContext(ctx).First(&fl, id).Error; err != nil {
		return ErrNotFound
	}
	if err := s.db.WithContext(ctx).Delete(&fl).Error; err != nil {
		return err
	}
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, friendLinksCacheKey).Err()
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "friend_link.delete", "friend_link", &id,
			fmt.Sprintf("删除友情链接「%s」", fl.Name), ip)
	}
	return nil
}

// ---------- Post Templates ----------

const postTemplatesCacheKey = "kubbs:post_templates"

// ListActivePostTemplates 查询已启用的发帖参考模板列表，优先读取并回填 Redis 缓存。
func (s *SiteService) ListActivePostTemplates(ctx context.Context) []model.PostTemplate {
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, postTemplatesCacheKey).Bytes(); err == nil {
			var cached []model.PostTemplate
			if json.Unmarshal(raw, &cached) == nil {
				return cached
			}
		}
	}
	var list []model.PostTemplate
	if s.db != nil {
		_ = s.db.WithContext(ctx).Where("is_active = 1").Order("sort_order ASC, id ASC").Find(&list).Error
	}
	if s.rdb != nil {
		if data, err := json.Marshal(list); err == nil {
			_ = s.rdb.Set(ctx, postTemplatesCacheKey, data, PostTemplatesCacheTTL).Err()
		}
	}
	return list
}

// ListAllPostTemplates 按排序权重和 ID 升序查询全部发帖模板用于后台管理。
func (s *SiteService) ListAllPostTemplates(ctx context.Context) []model.PostTemplate {
	var list []model.PostTemplate
	_ = s.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&list).Error
	return list
}

// SavePostTemplate 校验并新增或更新发帖参考模板，同时清除缓存并记录审计日志。
func (s *SiteService) SavePostTemplate(ctx context.Context, operator *model.User, id uint64, code, name, icon, titleHint, contentMD string, sortOrder int, isActive bool, ip string) error {
	code = strings.ToLower(strings.TrimSpace(code))
	name = strings.TrimSpace(name)
	icon = strings.TrimSpace(icon)
	titleHint = strings.TrimSpace(titleHint)
	contentMD = strings.TrimSpace(contentMD)
	if name == "" || contentMD == "" {
		return fmt.Errorf("%w: 模板名称和正文内容不能为空", ErrInvalidInput)
	}
	if icon == "" || !strings.HasPrefix(icon, "bi-") {
		icon = "bi-file-earmark-text"
	}
	if sortOrder <= 0 {
		sortOrder = 100
	}
	now := time.Now()
	if id == 0 {
		if code == "" {
			code = fmt.Sprintf("tpl-%d", now.Unix()%100000)
		}
		var dup int64
		_ = s.db.WithContext(ctx).Model(&model.PostTemplate{}).Where("code = ?", code).Count(&dup).Error
		if dup > 0 {
			return fmt.Errorf("%w: 模板标识 %s 已存在", ErrConflict, code)
		}
		tpl := model.PostTemplate{
			Code:      code,
			Name:      name,
			Icon:      icon,
			TitleHint: titleHint,
			ContentMD: contentMD + "\n",
			SortOrder: sortOrder,
			IsActive:  isActive,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := s.db.WithContext(ctx).Create(&tpl).Error; err != nil {
			return err
		}
		id = tpl.ID
	} else {
		if err := s.db.WithContext(ctx).Model(&model.PostTemplate{}).Where("id = ?", id).Updates(map[string]any{
			"name":       name,
			"icon":       icon,
			"title_hint": titleHint,
			"content_md": contentMD + "\n",
			"sort_order": sortOrder,
			"is_active":  isActive,
			"updated_at": now,
		}).Error; err != nil {
			return err
		}
	}
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, postTemplatesCacheKey).Err()
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminThreadsManage, "post_template.save", "post_template", &id,
			fmt.Sprintf("保存发帖模板「%s」(%s)", name, code), ip)
	}
	return nil
}

// DeletePostTemplate 删除指定发帖参考模板，清除缓存并记录审计日志。
func (s *SiteService) DeletePostTemplate(ctx context.Context, operator *model.User, id uint64, ip string) error {
	var tpl model.PostTemplate
	if err := s.db.WithContext(ctx).First(&tpl, id).Error; err != nil {
		return ErrNotFound
	}
	if err := s.db.WithContext(ctx).Delete(&tpl).Error; err != nil {
		return err
	}
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, postTemplatesCacheKey).Err()
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminThreadsManage, "post_template.delete", "post_template", &id,
			fmt.Sprintf("删除发帖模板「%s」", tpl.Name), ip)
	}
	return nil
}
