package model

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// AchievementMetricOption 描述后台可选的成就自动解锁指标类型。
type AchievementMetricOption struct {
	Code  string
	Label string
	Unit  string
}

var AchievementMetrics = []AchievementMetricOption{
	{Code: "user_id_lte", Label: "成员编号 ≤", Unit: "号"},
	{Code: "threads_count", Label: "发表主题 ≥", Unit: "篇"},
	{Code: "digest_count", Label: "精华主题 ≥", Unit: "篇"},
	{Code: "best_answers", Label: "最佳答案 ≥", Unit: "次"},
	{Code: "total_likes", Label: "累计获赞 ≥", Unit: "次"},
	{Code: "checkin_streak", Label: "连续签到 ≥", Unit: "天"},
	{Code: "reputation", Label: "社区威望 ≥", Unit: "点"},
	{Code: "followers_count", Label: "拥有粉丝 ≥", Unit: "位"},
	{Code: "manual", Label: "特殊纪念（不自动解锁）", Unit: ""},
}

// Achievement 定义可由后台动态管理的社区荣誉成就配置。
type Achievement struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Code        string    `gorm:"size:32;uniqueIndex;not null" json:"code"`
	Name        string    `gorm:"size:32;not null" json:"name"`
	Description string    `gorm:"size:255;not null" json:"description"`
	Icon        string    `gorm:"size:255;not null" json:"icon"`
	Tone        string    `gorm:"size:32;not null" json:"tone"`
	Metric      string    `gorm:"size:32;not null" json:"metric"`
	Threshold   uint      `gorm:"not null" json:"threshold"`
	SortOrder   int       `gorm:"not null" json:"sort_order"`
	IsActive    bool      `gorm:"not null" json:"is_active"`
	CreatedAt   time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
	UpdatedAt   time.Time `gorm:"autoUpdateTime:false;not null" json:"updated_at"`
}

// TableName 指定 Achievement 模型对应的数据库表名。
func (Achievement) TableName() string { return "achievements" }

// IsImageIcon 判断成就图标是否为图片路径或外部图片 URL。
func (a Achievement) IsImageIcon() bool {
	return strings.HasPrefix(a.Icon, "/") || strings.HasPrefix(a.Icon, "http://") || strings.HasPrefix(a.Icon, "https://")
}

// IsBootstrapIcon 判断成就图标是否为 Bootstrap Icons 类名。
func (a Achievement) IsBootstrapIcon() bool {
	return strings.HasPrefix(a.Icon, "bi-")
}

// PedestalTone 返回成就展台对应的渐变底座配色类名。
func (a Achievement) PedestalTone() string {
	if strings.HasPrefix(a.Tone, "medal-") {
		return "pedestal-" + strings.TrimPrefix(a.Tone, "medal-")
	}
	return "pedestal-gold"
}

// MetricSummary 返回人类可读的成就解锁条件摘要。
func (a Achievement) MetricSummary() string {
	for _, opt := range AchievementMetrics {
		if opt.Code == a.Metric {
			if opt.Code == "manual" {
				return opt.Label
			}
			return fmt.Sprintf("%s %d %s", opt.Label, a.Threshold, opt.Unit)
		}
	}
	return a.Description
}

// DefaultAchievements 返回系统内置的 8 项默认荣誉成就配置。
func DefaultAchievements() []Achievement {
	return []Achievement{
		{Code: "rising_star", Name: "初露锋芒", Description: "社区威望达到 30，成为活跃成员", Icon: "/static/medals/medal-patron.svg", Tone: "medal-gold", Metric: "reputation", Threshold: 30, SortOrder: 10, IsActive: true},
		{Code: "first_post", Name: "首帖破冰", Description: "发表第 1 篇社区主题", Icon: "/static/medals/medal-pioneer.svg", Tone: "medal-indigo", Metric: "threads_count", Threshold: 1, SortOrder: 20, IsActive: true},
		{Code: "digest_writer", Name: "精华写手", Description: "至少 1 篇主题入选精华", Icon: "/static/medals/medal-writer.svg", Tone: "medal-rose", Metric: "digest_count", Threshold: 1, SortOrder: 30, IsActive: true},
		{Code: "helpful_solver", Name: "热心解答", Description: "累计 3 次回复被采纳为最佳答案", Icon: "/static/medals/medal-helper.svg", Tone: "medal-teal", Metric: "best_answers", Threshold: 3, SortOrder: 40, IsActive: true},
		{Code: "popular_author", Name: "高赞作者", Description: "主题与回复累计获赞达到 20 次", Icon: "bi-heart-fill", Tone: "medal-rose", Metric: "total_likes", Threshold: 20, SortOrder: 50, IsActive: true},
		{Code: "streak_7", Name: "持之以恒", Description: "连续签到达到 7 天", Icon: "/static/medals/medal-owl.svg", Tone: "medal-slate", Metric: "checkin_streak", Threshold: 7, SortOrder: 60, IsActive: true},
		{Code: "reputation_250", Name: "社区中坚", Description: "社区威望达到 250", Icon: "bi-trophy-fill", Tone: "medal-gold", Metric: "reputation", Threshold: 250, SortOrder: 70, IsActive: true},
		{Code: "social_star", Name: "人气坛友", Description: "拥有至少 5 位社区粉丝", Icon: "/static/medals/medal-life.svg", Tone: "medal-green", Metric: "followers_count", Threshold: 5, SortOrder: 80, IsActive: true},
	}
}

var (
	achievementsMu     sync.RWMutex
	activeAchievements = DefaultAchievements()
)

// ActiveAchievements 返回当前内存缓存中的有效荣誉成就列表副本。
func ActiveAchievements() []Achievement {
	achievementsMu.RLock()
	defer achievementsMu.RUnlock()
	out := make([]Achievement, len(activeAchievements))
	copy(out, activeAchievements)
	return out
}

// SetActiveAchievements 用数据库最新配置刷新内存中的荣誉成就列表缓存。
func SetActiveAchievements(list []Achievement) {
	if len(list) == 0 {
		return
	}
	cp := make([]Achievement, len(list))
	copy(cp, list)
	sort.Slice(cp, func(i, j int) bool {
		if cp[i].SortOrder != cp[j].SortOrder {
			return cp[i].SortOrder < cp[j].SortOrder
		}
		return cp[i].ID < cp[j].ID
	})
	achievementsMu.Lock()
	activeAchievements = cp
	achievementsMu.Unlock()
}

// FindAchievement 按成就编码查找并返回对应的成就定义，未找到时返回 nil。
func FindAchievement(code string) *Achievement {
	achievementsMu.RLock()
	defer achievementsMu.RUnlock()
	for i := range activeAchievements {
		if activeAchievements[i].Code == code {
			cp := activeAchievements[i]
			return &cp
		}
	}
	return nil
}

// EquippedAchievementDef 返回用户当前佩戴的成就定义，未佩戴或已停用时返回 nil。
func (u User) EquippedAchievementDef() *Achievement {
	if u.EquippedAchievement == "" {
		return nil
	}
	return FindAchievement(u.EquippedAchievement)
}

type UserAchievement struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID     uint64    `gorm:"uniqueIndex:uk_user_achievements_user_code;index;not null" json:"user_id"`
	Code       string    `gorm:"size:32;uniqueIndex:uk_user_achievements_user_code;not null" json:"code"`
	UnlockedAt time.Time `gorm:"autoCreateTime:false;not null" json:"unlocked_at"`
}

// TableName 指定 UserAchievement 模型对应的数据库表名。
func (UserAchievement) TableName() string {
	return "user_achievements"
}
