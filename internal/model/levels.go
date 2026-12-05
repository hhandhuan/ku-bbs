package model

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

type UserLevel struct {
	Level             int       `gorm:"primaryKey;autoIncrement:false" json:"level"`
	Name              string    `gorm:"size:32;not null" json:"name"`
	MinReputation     uint      `gorm:"not null" json:"min_reputation"`
	Tone              string    `gorm:"size:32;not null" json:"tone"`
	AvatarDiscount    int       `gorm:"not null;default:100" json:"avatar_discount"`
	CoverDiscount     int       `gorm:"not null;default:100" json:"cover_discount"`
	CheckinBonusCoins int       `gorm:"not null;default:0" json:"checkin_bonus_coins"`
	UpdatedAt         time.Time `gorm:"autoUpdateTime:false;not null" json:"updated_at"`
}

// TableName 指定 UserLevel 模型对应的数据库表名。
func (UserLevel) TableName() string {
	return "user_levels"
}

type LevelToneOption struct {
	Tone  string
	Label string
}

var LevelTones = []LevelToneOption{
	{Tone: "lv-slate", Label: "清灰"},
	{Tone: "lv-teal", Label: "青碧"},
	{Tone: "lv-blue", Label: "晴蓝"},
	{Tone: "lv-indigo", Label: "靛青"},
	{Tone: "lv-purple", Label: "暮紫"},
	{Tone: "lv-amber", Label: "琥珀"},
	{Tone: "lv-rose", Label: "绯红"},
	{Tone: "lv-gold", Label: "鎏金"},
}

type LevelProgress struct {
	Current    UserLevel
	Next       *UserLevel
	CurrentRep uint
	NeedRep    uint
	Percent    int
	IsMax      bool
}

// DefaultUserLevels 返回系统内置的默认用户等级配置列表。
func DefaultUserLevels() []UserLevel {
	return []UserLevel{
		{Level: 1, Name: "初来乍到", MinReputation: 0, Tone: "lv-slate", AvatarDiscount: 100, CoverDiscount: 100, CheckinBonusCoins: 0},
		{Level: 2, Name: "社区新人", MinReputation: 15, Tone: "lv-teal", AvatarDiscount: 100, CoverDiscount: 100, CheckinBonusCoins: 1},
		{Level: 3, Name: "活跃坛友", MinReputation: 50, Tone: "lv-blue", AvatarDiscount: 50, CoverDiscount: 100, CheckinBonusCoins: 2},
		{Level: 4, Name: "资深玩家", MinReputation: 120, Tone: "lv-indigo", AvatarDiscount: 50, CoverDiscount: 50, CheckinBonusCoins: 3},
		{Level: 5, Name: "社区中坚", MinReputation: 250, Tone: "lv-purple", AvatarDiscount: 0, CoverDiscount: 50, CheckinBonusCoins: 4},
		{Level: 6, Name: "坛中名宿", MinReputation: 500, Tone: "lv-amber", AvatarDiscount: 0, CoverDiscount: 0, CheckinBonusCoins: 5},
		{Level: 7, Name: "一代宗师", MinReputation: 1000, Tone: "lv-rose", AvatarDiscount: 0, CoverDiscount: 0, CheckinBonusCoins: 6},
		{Level: 8, Name: "传奇元老", MinReputation: 2000, Tone: "lv-gold", AvatarDiscount: 0, CoverDiscount: 0, CheckinBonusCoins: 8},
	}
}

var (
	levelsMu     sync.RWMutex
	activeLevels = DefaultUserLevels()
)

// ActiveLevels 线程安全地返回当前生效的用户等级配置副本。
func ActiveLevels() []UserLevel {
	levelsMu.RLock()
	defer levelsMu.RUnlock()
	out := make([]UserLevel, len(activeLevels))
	copy(out, activeLevels)
	return out
}

// SetActiveLevels 按等级升序排序并线程安全地更新当前生效的用户等级配置。
func SetActiveLevels(levels []UserLevel) {
	if len(levels) == 0 {
		return
	}
	cp := make([]UserLevel, len(levels))
	copy(cp, levels)
	sort.Slice(cp, func(i, j int) bool { return cp[i].Level < cp[j].Level })
	levelsMu.Lock()
	activeLevels = cp
	levelsMu.Unlock()
}

// LevelForReputation 根据威望值匹配并返回对应的最高用户等级配置。
func LevelForReputation(rep uint) UserLevel {
	levels := ActiveLevels()
	cur := levels[0]
	for _, lv := range levels {
		if rep >= lv.MinReputation {
			cur = lv
		}
	}
	return cur
}

// EffectiveUploadCost 根据基础费用与折扣百分比计算四舍五入后的实际上传费用。
func EffectiveUploadCost(baseCost, discountPct int) int {
	if baseCost <= 0 || discountPct <= 0 {
		return 0
	}
	if discountPct >= 100 {
		return baseCost
	}
	return (baseCost*discountPct + 50) / 100
}

// LevelInfo 返回用户当前威望值对应的等级完整信息。
func (u User) LevelInfo() UserLevel {
	return LevelForReputation(u.Reputation)
}

// Level 返回用户当前的数字等级。
func (u User) Level() int {
	return u.LevelInfo().Level
}

// LevelLabel 返回用户当前等级的展示标签（如 "LV1 初来乍到"）。
func (u User) LevelLabel() string {
	info := u.LevelInfo()
	return fmt.Sprintf("LV%d %s", info.Level, info.Name)
}

// LevelTone 返回用户当前等级对应的徽章色调样式名。
func (u User) LevelTone() string {
	tone := u.LevelInfo().Tone
	if tone == "" {
		return "lv-slate"
	}
	return tone
}

// LevelProgress 计算并返回用户当前等级及距离下一等级的威望进度。
func (u User) LevelProgress() LevelProgress {
	levels := ActiveLevels()
	curIdx := 0
	for i, lv := range levels {
		if u.Reputation >= lv.MinReputation {
			curIdx = i
		}
	}
	cur := levels[curIdx]
	if curIdx+1 >= len(levels) {
		return LevelProgress{
			Current:    cur,
			CurrentRep: u.Reputation,
			Percent:    100,
			IsMax:      true,
		}
	}
	next := levels[curIdx+1]
	span := int(next.MinReputation) - int(cur.MinReputation)
	gained := int(u.Reputation) - int(cur.MinReputation)
	pct := 100
	if span > 0 {
		pct = gained * 100 / span
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
	}
	var need uint
	if next.MinReputation > u.Reputation {
		need = next.MinReputation - u.Reputation
	}
	return LevelProgress{
		Current:    cur,
		Next:       &next,
		CurrentRep: u.Reputation,
		NeedRep:    need,
		Percent:    pct,
		IsMax:      false,
	}
}

// PerkSummary 汇总并返回该等级包含的头像、封面折扣与签到加成权益文案。
func (l UserLevel) PerkSummary() string {
	parts := make([]string, 0, 3)
	if l.AvatarDiscount == 0 {
		parts = append(parts, "自定义头像免费")
	} else if l.AvatarDiscount < 100 {
		parts = append(parts, fmt.Sprintf("头像上传 %.1f 折", float64(l.AvatarDiscount)/10))
	}
	if l.CoverDiscount == 0 {
		parts = append(parts, "自定义封面免费")
	} else if l.CoverDiscount < 100 {
		parts = append(parts, fmt.Sprintf("封面上传 %.1f 折", float64(l.CoverDiscount)/10))
	}
	if l.CheckinBonusCoins > 0 {
		parts = append(parts, fmt.Sprintf("签到额外 +%d 币", l.CheckinBonusCoins))
	}
	if len(parts) == 0 {
		return "基础社区互动权限"
	}
	res := parts[0]
	for i := 1; i < len(parts); i++ {
		res += " · " + parts[i]
	}
	return res
}

// AvatarFrameClass 为高等级用户（LV6 及以上）返回对应的荣誉头像框 CSS 类名。
func (u User) AvatarFrameClass() string {
	switch lv := u.Level(); {
	case lv >= 8:
		return "forum-avatar-frame-gold"
	case lv == 7:
		return "forum-avatar-frame-rose"
	case lv == 6:
		return "forum-avatar-frame-amber"
	default:
		return ""
	}
}
