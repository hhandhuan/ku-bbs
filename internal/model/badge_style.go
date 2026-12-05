package model

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// BadgeVariants 管理后台可选的等级/成就徽章填充风格（克制耐看的社区三档风格）。
var BadgeVariants = []RoleTagOption{
	{Value: "soft", Label: "柔和浅底"},
	{Value: "outline", Label: "极简描边"},
	{Value: "solid", Label: "沉稳实色"},
}

// LevelBadgeIcons 管理后台可选的等级徽章前缀图标。
var LevelBadgeIcons = []BoardIconOption{
	{Icon: "none", Label: "纯文字"},
	{Icon: "bi-award-fill", Label: "勋章"},
	{Icon: "bi-shield-fill", Label: "盾牌"},
	{Icon: "bi-star-fill", Label: "星标"},
	{Icon: "bi-lightning-fill", Label: "闪电"},
}

// LevelBadgeConfig 定义全站等级徽章的动态视觉样式配置（存储于 site_settings[level_badge_style]）。
type LevelBadgeConfig struct {
	Variant     string `json:"variant"`      // soft / outline / solid
	Shape       string `json:"shape"`        // rounded / pill / square
	Icon        string `json:"icon"`         // none / bi-*
	CompactName bool   `json:"compact_name"` // 帖内紧凑场景是否一并显示等级称号
}

// AchievementBadgeConfig 定义全站荣誉成就佩戴徽章的动态视觉样式配置（存储于 site_settings[achievement_badge_style]）。
type AchievementBadgeConfig struct {
	Variant  string `json:"variant"`   // soft / outline / solid
	Shape    string `json:"shape"`     // pill / rounded / square
	ShowIcon bool   `json:"show_icon"` // 是否展示成就图标
	Shimmer  bool   `json:"shimmer"`   // 鎏金成就微弱流光开关（默认关闭）
}

var (
	levelBadgeCfgMu     sync.RWMutex
	activeLevelBadgeCfg = DefaultLevelBadgeConfig()

	achBadgeCfgMu     sync.RWMutex
	activeAchBadgeCfg = DefaultAchievementBadgeConfig()
)

// DefaultLevelBadgeConfig 返回系统默认的等级徽章全局样式配置。
func DefaultLevelBadgeConfig() LevelBadgeConfig {
	return LevelBadgeConfig{
		Variant:     "soft",
		Shape:       "rounded",
		Icon:        "none",
		CompactName: false,
	}
}

// ActiveLevelBadgeConfig 返回当前生效的等级徽章全局样式配置。
func ActiveLevelBadgeConfig() LevelBadgeConfig {
	levelBadgeCfgMu.RLock()
	defer levelBadgeCfgMu.RUnlock()
	return activeLevelBadgeCfg
}

// SetLevelBadgeConfig 更新内存中缓存的等级徽章全局样式配置。
func SetLevelBadgeConfig(cfg LevelBadgeConfig) {
	if cfg.Variant != "soft" && cfg.Variant != "outline" && cfg.Variant != "solid" {
		cfg.Variant = "soft"
	}
	if cfg.Shape != "rounded" && cfg.Shape != "pill" && cfg.Shape != "square" {
		cfg.Shape = "rounded"
	}
	if cfg.Icon == "" {
		cfg.Icon = "none"
	}
	levelBadgeCfgMu.Lock()
	activeLevelBadgeCfg = cfg
	levelBadgeCfgMu.Unlock()
}

// ApplyLevelBadgeConfigJSON 从 JSON 字符串解析并刷新等级徽章全局样式配置。
func ApplyLevelBadgeConfigJSON(raw string) {
	cfg := DefaultLevelBadgeConfig()
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	SetLevelBadgeConfig(cfg)
}

// DefaultAchievementBadgeConfig 返回系统默认的成就徽章全局样式配置。
func DefaultAchievementBadgeConfig() AchievementBadgeConfig {
	return AchievementBadgeConfig{
		Variant:  "soft",
		Shape:    "pill",
		ShowIcon: true,
		Shimmer:  false,
	}
}

// ActiveAchievementBadgeConfig 返回当前生效的成就徽章全局样式配置。
func ActiveAchievementBadgeConfig() AchievementBadgeConfig {
	achBadgeCfgMu.RLock()
	defer achBadgeCfgMu.RUnlock()
	return activeAchBadgeCfg
}

// SetAchievementBadgeConfig 更新内存中缓存的成就徽章全局样式配置。
func SetAchievementBadgeConfig(cfg AchievementBadgeConfig) {
	if cfg.Variant != "soft" && cfg.Variant != "outline" && cfg.Variant != "solid" {
		cfg.Variant = "soft"
	}
	if cfg.Shape != "pill" && cfg.Shape != "rounded" && cfg.Shape != "square" {
		cfg.Shape = "pill"
	}
	achBadgeCfgMu.Lock()
	activeAchBadgeCfg = cfg
	achBadgeCfgMu.Unlock()
}

// ApplyAchievementBadgeConfigJSON 从 JSON 字符串解析并刷新成就徽章全局样式配置。
func ApplyAchievementBadgeConfigJSON(raw string) {
	cfg := DefaultAchievementBadgeConfig()
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	SetAchievementBadgeConfig(cfg)
}

// LevelBadgeClass 返回用户当前等级徽章的完整 CSS 类名（色阶 + 风格 + 形态）。
func (u User) LevelBadgeClass() string {
	return formatLevelBadgeClass(u.LevelTone())
}

// LevelBadgeIcon 返回等级徽章的前缀图标类名，纯文字模式返回空串。
func (u User) LevelBadgeIcon() string {
	icon := ActiveLevelBadgeConfig().Icon
	if icon == "none" {
		return ""
	}
	return icon
}

// LevelCompactLabel 返回帖内等紧凑场景的等级文案（根据后台设置显示 "LV5" 或 "LV5 社区中坚"）。
func (u User) LevelCompactLabel() string {
	if ActiveLevelBadgeConfig().CompactName {
		return u.LevelLabel()
	}
	return fmt.Sprintf("LV%d", u.Level())
}

// BadgeClass 返回该等级配置在后台表格与预览中的完整 CSS 类名。
func (l UserLevel) BadgeClass() string {
	tone := l.Tone
	if tone == "" {
		tone = "lv-slate"
	}
	return formatLevelBadgeClass(tone)
}

// BadgeIcon 返回该等级徽章当前生效的前缀图标类名。
func (l UserLevel) BadgeIcon() string {
	icon := ActiveLevelBadgeConfig().Icon
	if icon == "none" {
		return ""
	}
	return icon
}

// formatLevelBadgeClass 组合等级色阶与全局风格/形态类名。
func formatLevelBadgeClass(tone string) string {
	cfg := ActiveLevelBadgeConfig()
	parts := []string{tone}
	if cfg.Variant != "" && cfg.Variant != "soft" {
		parts = append(parts, "lv-var-"+cfg.Variant)
	}
	if cfg.Shape != "" && cfg.Shape != "rounded" {
		parts = append(parts, "lv-shape-"+cfg.Shape)
	}
	return strings.Join(parts, " ")
}

// BadgeClass 返回成就佩戴徽章的完整 CSS 类名（配色 + 风格 + 形态 + 流光开关）。
func (a Achievement) BadgeClass() string {
	cfg := ActiveAchievementBadgeConfig()
	tone := a.Tone
	if tone == "" {
		tone = "medal-gold"
	}
	parts := []string{tone}
	if cfg.Variant != "" && cfg.Variant != "soft" {
		parts = append(parts, "medal-var-"+cfg.Variant)
	}
	if cfg.Shape != "" && cfg.Shape != "pill" {
		parts = append(parts, "medal-shape-"+cfg.Shape)
	}
	if cfg.Shimmer && tone == "medal-gold" {
		parts = append(parts, "medal-shimmer")
	}
	return strings.Join(parts, " ")
}

// ShowBadgeIcon 返回成就佩戴徽章是否显示图标。
func (a Achievement) ShowBadgeIcon() bool {
	return ActiveAchievementBadgeConfig().ShowIcon
}

// RoleTagConfig 定义全站自定义头衔的动态视觉样式配置（存储于 shop_items[custom_role].config_json）。
type RoleTagConfig struct {
	StyleMode string `json:"style_mode"` // auto / level / achievement / fixed
	Tone      string `json:"tone"`       // fixed 模式或默认兜底配色
	Icon      string `json:"icon"`       // auto / none / bi-*
	Shape     string `json:"shape"`      // rounded / pill / square
	Glow      bool   `json:"glow"`       // 是否启用高阶高光质感
}

// RoleTagOption 描述管理后台自定义头衔样式的单选项。
type RoleTagOption struct {
	Value string
	Label string
}

// RoleTagModes 管理后台可选的自定义头衔配色联动模式。
var RoleTagModes = []RoleTagOption{
	{Value: "auto", Label: "智能联动（管理员 > 成就 > 等级）"},
	{Value: "level", Label: "仅跟随当前等级色阶"},
	{Value: "achievement", Label: "优先跟随已佩戴荣誉成就"},
	{Value: "fixed", Label: "全站统一固定样式"},
}

// RoleTagTones 管理后台可选的自定义头衔配色方案。
var RoleTagTones = []BoardToneOption{
	{Tone: "role-admin", Label: "玫金"},
	{Tone: "role-gold", Label: "鎏金"},
	{Tone: "role-amber", Label: "琥珀"},
	{Tone: "role-rose", Label: "玫红"},
	{Tone: "role-purple", Label: "紫韵"},
	{Tone: "role-indigo", Label: "靛蓝"},
	{Tone: "role-blue", Label: "天蓝"},
	{Tone: "role-teal", Label: "青绿"},
	{Tone: "role-green", Label: "翠绿"},
	{Tone: "role-slate", Label: "冷灰"},
}

// RoleTagIcons 管理后台可选的自定义头衔前缀图标。
var RoleTagIcons = []BoardIconOption{
	{Icon: "auto", Label: "自动匹配"},
	{Icon: "none", Label: "无图标"},
	{Icon: "bi-tag-fill", Label: "标签"},
	{Icon: "bi-stars", Label: "星辉"},
	{Icon: "bi-gem", Label: "宝石"},
	{Icon: "bi-award-fill", Label: "勋章"},
	{Icon: "bi-shield-fill-check", Label: "盾牌"},
	{Icon: "bi-patch-check-fill", Label: "认证"},
	{Icon: "bi-lightning-fill", Label: "闪电"},
	{Icon: "bi-fire", Label: "烈焰"},
	{Icon: "bi-trophy-fill", Label: "奖杯"},
	{Icon: "bi-heart-fill", Label: "红心"},
}

// RoleTagShapes 管理后台可选的自定义头衔边框形态。
var RoleTagShapes = []RoleTagOption{
	{Value: "rounded", Label: "经典微圆角"},
	{Value: "pill", Label: "胶囊圆角"},
	{Value: "square", Label: "利落直角"},
}

var (
	roleTagCfgMu     sync.RWMutex
	activeRoleTagCfg = DefaultRoleTagConfig()
)

// DefaultRoleTagConfig 返回系统默认的自定义头衔样式配置。
func DefaultRoleTagConfig() RoleTagConfig {
	return RoleTagConfig{
		StyleMode: "auto",
		Tone:      "role-indigo",
		Icon:      "auto",
		Shape:     "rounded",
		Glow:      true,
	}
}

// ActiveRoleTagConfig 返回当前生效的自定义头衔全局样式配置。
func ActiveRoleTagConfig() RoleTagConfig {
	roleTagCfgMu.RLock()
	defer roleTagCfgMu.RUnlock()
	return activeRoleTagCfg
}

// SetRoleTagConfig 更新内存中缓存的自定义头衔全局样式配置。
func SetRoleTagConfig(cfg RoleTagConfig) {
	def := DefaultRoleTagConfig()
	if cfg.StyleMode != "auto" && cfg.StyleMode != "level" && cfg.StyleMode != "achievement" && cfg.StyleMode != "fixed" {
		cfg.StyleMode = def.StyleMode
	}
	if !strings.HasPrefix(cfg.Tone, "role-") {
		cfg.Tone = def.Tone
	}
	if cfg.Icon == "" {
		cfg.Icon = def.Icon
	}
	if cfg.Shape != "rounded" && cfg.Shape != "pill" && cfg.Shape != "square" {
		cfg.Shape = def.Shape
	}
	roleTagCfgMu.Lock()
	activeRoleTagCfg = cfg
	roleTagCfgMu.Unlock()
}

// ApplyRoleTagConfigJSON 从商城道具 custom_role 的 config_json 解析并刷新自定义头衔全局样式配置。
func ApplyRoleTagConfigJSON(raw json.RawMessage) {
	cfg := DefaultRoleTagConfig()
	if len(raw) > 0 {
		var m map[string]any
		if json.Unmarshal(raw, &m) == nil {
			if v, ok := m["style_mode"].(string); ok && v != "" {
				cfg.StyleMode = v
			}
			if v, ok := m["tone"].(string); ok && v != "" {
				cfg.Tone = v
			}
			if v, ok := m["icon"].(string); ok && v != "" {
				cfg.Icon = v
			}
			if v, ok := m["shape"].(string); ok && v != "" {
				cfg.Shape = v
			}
			if v, ok := m["glow"].(bool); ok {
				cfg.Glow = v
			}
		}
	}
	SetRoleTagConfig(cfg)
}

// RoleTagTone 根据后台样式配置以及管理员身份、当前佩戴荣誉成就或社区等级，返回自定义头衔的配色类名。
func (u User) RoleTagTone() string {
	cfg := ActiveRoleTagConfig()
	switch cfg.StyleMode {
	case "fixed":
		return cfg.Tone
	case "level":
		lvTone := u.LevelTone()
		if strings.HasPrefix(lvTone, "lv-") {
			return "role-" + strings.TrimPrefix(lvTone, "lv-")
		}
		return cfg.Tone
	case "achievement":
		if ach := u.EquippedAchievementDef(); ach != nil {
			if strings.HasPrefix(ach.Tone, "medal-") {
				return "role-" + strings.TrimPrefix(ach.Tone, "medal-")
			}
			return "role-gold"
		}
		return cfg.Tone
	default: // auto
		if u.IsAdmin {
			return "role-admin"
		}
		if ach := u.EquippedAchievementDef(); ach != nil {
			if strings.HasPrefix(ach.Tone, "medal-") {
				return "role-" + strings.TrimPrefix(ach.Tone, "medal-")
			}
			return "role-gold"
		}
		lvTone := u.LevelTone()
		if strings.HasPrefix(lvTone, "lv-") {
			return "role-" + strings.TrimPrefix(lvTone, "lv-")
		}
		return cfg.Tone
	}
}

// RoleTagClass 返回自定义头衔的完整样式类名（配色 + 形态 + 阶梯质感修饰）。
func (u User) RoleTagClass() string {
	cfg := ActiveRoleTagConfig()
	parts := []string{u.RoleTagTone()}
	switch cfg.Shape {
	case "pill":
		parts = append(parts, "role-shape-pill")
	case "square":
		parts = append(parts, "role-shape-square")
	}
	if cfg.Glow {
		ach := u.EquippedAchievementDef()
		lv := u.Level()
		switch {
		case cfg.StyleMode == "fixed" || u.IsAdmin || lv >= 7 || (ach != nil && ach.Tone == "medal-gold"):
			parts = append(parts, "role-tier-high")
		case lv >= 4 || ach != nil:
			parts = append(parts, "role-tier-mid")
		}
	}
	return strings.Join(parts, " ")
}

// RoleTagIcon 根据后台图标配置及身份、佩戴成就与当前等级返回头衔前缀图标类名，隐藏时返回空串。
func (u User) RoleTagIcon() string {
	cfg := ActiveRoleTagConfig()
	switch cfg.Icon {
	case "none":
		return ""
	case "", "auto":
		if u.IsAdmin {
			return "bi-shield-fill-check"
		}
		if u.EquippedAchievementDef() != nil {
			return "bi-stars"
		}
		lv := u.Level()
		if lv >= 7 {
			return "bi-gem"
		}
		if lv >= 4 {
			return "bi-award-fill"
		}
		return "bi-tag-fill"
	default:
		return cfg.Icon
	}
}

// RoleTagSourceLabel 返回头衔当前视觉样式的跟随来源说明，用于商城预览展示。
func (u User) RoleTagSourceLabel() string {
	cfg := ActiveRoleTagConfig()
	switch cfg.StyleMode {
	case "fixed":
		return "站点统一专属样式"
	case "level":
		return fmt.Sprintf("当前等级 %s 色阶", u.LevelLabel())
	case "achievement":
		if ach := u.EquippedAchievementDef(); ach != nil {
			return fmt.Sprintf("成就「%s」主题色", ach.Name)
		}
		return "站点默认主题色"
	default:
		if u.IsAdmin {
			return "管理员专属徽记"
		}
		if ach := u.EquippedAchievementDef(); ach != nil {
			return fmt.Sprintf("成就「%s」主题色", ach.Name)
		}
		return fmt.Sprintf("当前等级 %s 色阶", u.LevelLabel())
	}
}
