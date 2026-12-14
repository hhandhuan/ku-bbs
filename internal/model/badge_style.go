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
	Variant     string `json:"variant"`      // 风格：soft（浅底）/ outline（描边）/ solid（实色）
	Shape       string `json:"shape"`        // 形状：rounded（圆角）/ pill（胶囊）/ square（直角）
	Icon        string `json:"icon"`         // 前缀图标：none（无图标）或 bi-* 图标类名
	CompactName bool   `json:"compact_name"` // 帖内紧凑场景是否一并显示等级称号
}

// AchievementBadgeConfig 定义全站成就佩戴徽章的视觉样式配置（存储于 site_settings[achievement_badge_style]）。
type AchievementBadgeConfig struct {
	Variant  string `json:"variant"`   // 风格：soft（浅底）/ outline（描边）/ solid（实色）
	Shape    string `json:"shape"`     // 形状：pill（胶囊）/ rounded（圆角）/ square（直角）
	ShowIcon bool   `json:"show_icon"` // 是否展示成就图标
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

// BadgeClass 返回成就佩戴徽章的完整 CSS 类名（配色 + 风格 + 形态）。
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
	return strings.Join(parts, " ")
}

// ShowBadgeIcon 返回成就佩戴徽章是否显示图标。
func (a Achievement) ShowBadgeIcon() bool {
	return ActiveAchievementBadgeConfig().ShowIcon
}

// RoleTagOption 描述管理后台徽章形态/风格的单选项。
type RoleTagOption struct {
	Value string
	Label string
}

// RoleTagShapes 管理后台可选的徽章边框形态。
var RoleTagShapes = []RoleTagOption{
	{Value: "rounded", Label: "经典微圆角"},
	{Value: "pill", Label: "胶囊圆角"},
	{Value: "square", Label: "利落直角"},
}
