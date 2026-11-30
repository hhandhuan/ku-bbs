package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"kubbsv2/internal/model"
)

type CoinService struct {
	db      *gorm.DB
	rdb     *redis.Client
	siteSvc *SiteService
}

// NewCoinService 创建并返回铜币、签到与商城服务实例。
func NewCoinService(db *gorm.DB, rdb *redis.Client, siteSvc *SiteService) *CoinService {
	return &CoinService{db: db, rdb: rdb, siteSvc: siteSvc}
}

// checkinBitmapKeyFor 返回指定日期对应的 Redis 签到 Bitmap 键名。
func checkinBitmapKeyFor(t time.Time) string {
	return "kubbs:checkin:" + t.Format("20060102")
}

// calcCheckinStreak 通过逐日检查 Redis 签到 Bitmap 计算用户的连续签到天数。
func (s *CoinService) calcCheckinStreak(ctx context.Context, userID uint64, includeToday bool) int {
	if userID == 0 {
		return 0
	}
	streak := 0
	now := time.Now()
	startOffset := 0
	if !includeToday {
		startOffset = 1
	}
	for d := startOffset; d < 365; d++ {
		key := checkinBitmapKeyFor(now.AddDate(0, 0, -d))
		bit, err := s.rdb.GetBit(ctx, key, int64(userID)).Result()
		if err != nil || bit == 0 {
			break
		}
		streak++
	}
	return streak
}

// CheckinStatus 查询用户今日签到状态、全站今日签到总人数以及用户连续签到天数。
func (s *CoinService) CheckinStatus(ctx context.Context, userID uint64) (bool, int64, int) {
	key := checkinBitmapKeyFor(time.Now())
	count, _ := s.rdb.BitCount(ctx, key, nil).Result()
	if userID == 0 {
		return false, count, 0
	}
	bit, _ := s.rdb.GetBit(ctx, key, int64(userID)).Result()
	checkedIn := bit == 1
	streak := s.calcCheckinStreak(ctx, userID, checkedIn)
	return checkedIn, count, streak
}

// CheckIn 处理用户每日签到，通过 Redis Bitmap 防重，在事务中发放铜币、连签奖励与威望。
func (s *CoinService) CheckIn(ctx context.Context, userID uint64) (int64, uint, int, int, error) {
	key := checkinBitmapKeyFor(time.Now())
	prev, err := s.rdb.SetBit(ctx, key, int64(userID), 1).Result()
	if err != nil {
		return 0, 0, 0, 0, err
	}
	// Keep 45 days so consecutive streak calculations remain accurate
	_ = s.rdb.Expire(ctx, key, 45*24*time.Hour).Err()
	if prev == 1 {
		return 0, 0, 0, 0, fmt.Errorf("%w: 今日已经签到过了", ErrConflict)
	}

	cfg := DefaultSiteConfig("")
	if s.siteSvc != nil {
		cfg = s.siteSvc.GetConfig(ctx)
	}
	streak := s.calcCheckinStreak(ctx, userID, true)
	bonus := 0
	if streak > 0 && streak%7 == 0 && cfg.Streak7Bonus > 0 {
		bonus = cfg.Streak7Bonus
	}

	var balance uint
	var leveledUp bool
	now := time.Now()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u model.User
		if err := tx.Select("coins, reputation").First(&u, userID).Error; err != nil {
			return err
		}
		lv := model.LevelForReputation(u.Reputation)
		totalDaily := cfg.CheckinCoins + lv.CheckinBonusCoins

		var txErr error
		if totalDaily > 0 {
			reason := fmt.Sprintf("每日签到奖励（连签第 %d 天）", streak)
			if lv.CheckinBonusCoins > 0 {
				reason = fmt.Sprintf("每日签到奖励（连签第 %d 天，含 LV%d 等级加成 +%d 币）", streak, lv.Level, lv.CheckinBonusCoins)
			}
			balance, txErr = adjustCoinsTx(tx, userID, totalDaily, "checkin", nil, reason, now)
			if txErr != nil {
				return txErr
			}
		} else {
			balance = u.Coins
		}
		if bonus > 0 {
			balance, txErr = adjustCoinsTx(tx, userID, bonus, "checkin_bonus", nil, fmt.Sprintf("连续签到 %d 天额外奖励", streak), now)
			if txErr != nil {
				return txErr
			}
		}
		leveledUp, txErr = grantReputationTx(ctx, tx, s.rdb, userID, 1, false, now)
		return txErr
	})
	if err != nil {
		_ = s.rdb.SetBit(ctx, key, int64(userID), 0).Err()
		return 0, 0, 0, 0, err
	}
	if leveledUp {
		invalidateUnreadCache(ctx, s.rdb, userID)
	}
	count, _ := s.rdb.BitCount(ctx, key, nil).Result()
	return count, balance, streak, bonus, nil
}

type CheckinCalendarDay struct {
	Day       int    `json:"day"`
	Date      string `json:"date"`
	CheckedIn bool   `json:"checked_in"`
	IsToday   bool   `json:"is_today"`
	CanRetro  bool   `json:"can_retro"`
}

type CheckinCalendar struct {
	Year              int                  `json:"year"`
	Month             int                  `json:"month"`
	FirstWeekday      int                  `json:"first_weekday"` // 0=Sun..6=Sat
	CheckedDays       int                  `json:"checked_days"`
	Streak            int                  `json:"streak"`
	RetroCardPrice    uint                 `json:"retro_card_price"`
	RetroCardActive   bool                 `json:"retro_card_active"`
	RetroMaxDaysAgo   int                  `json:"retro_max_days_ago"`
	RetroMonthlyLimit int                  `json:"retro_monthly_limit"`
	RetroUsedCount    int                  `json:"retro_used_count"`
	Days              []CheckinCalendarDay `json:"days"`
}

// getRetroConfig 读取补签卡道具的价格、上架状态、可补签天数窗口及月度次数上限。
func (s *CoinService) getRetroConfig(ctx context.Context) (price uint, active bool, maxDaysAgo int, monthlyLimit int) {
	price = 20
	active = true
	maxDaysAgo = 3
	monthlyLimit = 3
	var item model.ShopItem
	if err := s.db.WithContext(ctx).Where("code = ?", "retro_checkin").First(&item).Error; err == nil {
		price = item.Price
		active = item.IsActive
		if v := item.ConfigInt("max_days_ago", 3); v >= 1 && v <= 7 {
			maxDaysAgo = v
		}
		if v := item.ConfigInt("monthly_limit", 3); v >= 1 && v <= 10 {
			monthlyLimit = v
		}
	}
	return
}

// GetCheckinCalendar 生成用户当月签到日历数据，包含每日签到状态、可补签标记及连签天数。
func (s *CoinService) GetCheckinCalendar(ctx context.Context, userID uint64) CheckinCalendar {
	now := time.Now()
	loc := now.Location()
	firstDay := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	nextMonth := firstDay.AddDate(0, 1, 0)
	daysInMonth := int(nextMonth.Sub(firstDay).Hours() / 24)
	todayDay := now.Day()

	retroPrice, retroActive, maxDaysAgo, monthlyLimit := s.getRetroConfig(ctx)
	earliestRetro := todayStart.AddDate(0, 0, -maxDaysAgo)

	var joinDay time.Time
	var retroUsed int64
	if userID > 0 && s.db != nil {
		var u model.User
		if err := s.db.WithContext(ctx).Select("created_at").First(&u, userID).Error; err == nil {
			joinDay = time.Date(u.CreatedAt.In(loc).Year(), u.CreatedAt.In(loc).Month(), u.CreatedAt.In(loc).Day(), 0, 0, 0, 0, loc)
		}
		_ = s.db.WithContext(ctx).Model(&model.CoinLog{}).
			Where("user_id = ? AND biz_type = 'retro_checkin' AND created_at >= ?", userID, firstDay).
			Count(&retroUsed).Error
	}

	cal := CheckinCalendar{
		Year:              now.Year(),
		Month:             int(now.Month()),
		FirstWeekday:      int(firstDay.Weekday()),
		RetroCardPrice:    retroPrice,
		RetroCardActive:   retroActive,
		RetroMaxDaysAgo:   maxDaysAgo,
		RetroMonthlyLimit: monthlyLimit,
		RetroUsedCount:    int(retroUsed),
		Days:              make([]CheckinCalendarDay, 0, daysInMonth),
	}

	checkedToday := false
	for d := 1; d <= daysInMonth; d++ {
		cur := time.Date(now.Year(), now.Month(), d, 0, 0, 0, 0, loc)
		key := checkinBitmapKeyFor(cur)
		bit := int64(0)
		if userID > 0 && s.rdb != nil {
			bit, _ = s.rdb.GetBit(ctx, key, int64(userID)).Result()
		}
		ok := bit == 1
		if ok {
			cal.CheckedDays++
		}
		if d == todayDay {
			checkedToday = ok
		}
		withinWindow := cur.Before(todayStart) && !cur.Before(earliestRetro) && (joinDay.IsZero() || !cur.Before(joinDay))
		canRetro := retroActive && int(retroUsed) < monthlyLimit && withinWindow && !ok
		cal.Days = append(cal.Days, CheckinCalendarDay{
			Day:       d,
			Date:      cur.Format("2006-01-02"),
			CheckedIn: ok,
			IsToday:   d == todayDay,
			CanRetro:  canRetro,
		})
	}
	cal.Streak = s.calcCheckinStreak(ctx, userID, checkedToday)
	return cal
}

// RetroCheckIn 校验补签窗口与月度上限后，在事务中扣除铜币、增加威望并回填历史签到记录。
func (s *CoinService) RetroCheckIn(ctx context.Context, userID uint64, dateStr string) (streak int, balance uint, spent int, err error) {
	now := time.Now()
	loc := now.Location()
	target, parseErr := time.ParseInLocation("2006-01-02", strings.TrimSpace(dateStr), loc)
	if parseErr != nil {
		return 0, 0, 0, fmt.Errorf("%w: 日期格式无效", ErrInvalidInput)
	}
	firstDay := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)

	retroPrice, retroActive, maxDaysAgo, monthlyLimit := s.getRetroConfig(ctx)
	if !retroActive {
		return 0, 0, 0, fmt.Errorf("%w: 补签卡当前已下架", ErrForbidden)
	}
	earliestRetro := todayStart.AddDate(0, 0, -maxDaysAgo)
	if target.Year() != now.Year() || target.Month() != now.Month() || !target.Before(todayStart) || target.Before(earliestRetro) {
		return 0, 0, 0, fmt.Errorf("%w: 仅支持补签本月近 %d 天内的漏签日期", ErrInvalidInput, maxDaysAgo)
	}

	key := checkinBitmapKeyFor(target)
	bit, _ := s.rdb.GetBit(ctx, key, int64(userID)).Result()
	if bit == 1 {
		return 0, 0, 0, fmt.Errorf("%w: 该日期已签到，无需补签", ErrConflict)
	}

	price := int(retroPrice)
	var leveledUp bool
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u model.User
		if err := tx.Select("coins, created_at").First(&u, userID).Error; err != nil {
			return err
		}
		joinDay := time.Date(u.CreatedAt.In(loc).Year(), u.CreatedAt.In(loc).Month(), u.CreatedAt.In(loc).Day(), 0, 0, 0, 0, loc)
		if target.Before(joinDay) {
			return fmt.Errorf("%w: 不能补签注册日期之前的记录", ErrInvalidInput)
		}
		var used int64
		_ = tx.Model(&model.CoinLog{}).
			Where("user_id = ? AND biz_type = 'retro_checkin' AND created_at >= ?", userID, firstDay).
			Count(&used).Error
		if int(used) >= monthlyLimit {
			return fmt.Errorf("%w: 本月补签次数已达上限（%d 次）", ErrConflict, monthlyLimit)
		}

		var txErr error
		if price > 0 {
			balance, txErr = adjustCoinsTx(tx, userID, -price, "retro_checkin", nil, fmt.Sprintf("使用补签卡补签 %s", target.Format("2006-01-02")), now)
			if txErr != nil {
				return txErr
			}
			spent = price
		} else {
			balance = u.Coins
		}
		leveledUp, txErr = grantReputationTx(ctx, tx, s.rdb, userID, 1, false, now)
		return txErr
	})
	if err != nil {
		return 0, 0, 0, err
	}

	_ = s.rdb.SetBit(ctx, key, int64(userID), 1).Err()
	_ = s.rdb.Expire(ctx, key, 45*24*time.Hour).Err()
	if leveledUp {
		invalidateUnreadCache(ctx, s.rdb, userID)
	}
	_, _, newStreak := s.CheckinStatus(ctx, userID)
	return newStreak, balance, spent, nil
}

// TipThread 在事务中完成主题打赏的铜币转账、主题累计打赏统计更新及站内通知发送。
func (s *CoinService) TipThread(ctx context.Context, senderID, threadID uint64, amount int) (uint, uint, error) {
	if amount != 5 && amount != 10 && amount != 20 {
		return 0, 0, fmt.Errorf("%w: 打赏金额仅支持 5 / 10 / 20 铜币", ErrInvalidInput)
	}
	now := time.Now()
	var totalTips, balance uint
	var receiverID uint64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var t model.Thread
		if err := tx.Where("id = ? AND deleted_at IS NULL", threadID).First(&t).Error; err != nil {
			return ErrNotFound
		}
		if t.UserID == senderID {
			return fmt.Errorf("%w: 不能给自己发布的主题打赏", ErrInvalidInput)
		}
		receiverID = t.UserID

		var err error
		balance, err = adjustCoinsTx(tx, senderID, -amount, "tip_out", &t.ID, fmt.Sprintf("打赏主题《%s》", t.Title), now)
		if err != nil {
			return err
		}
		if _, err := adjustCoinsTx(tx, t.UserID, amount, "tip_in", &t.ID, fmt.Sprintf("收到主题《%s》打赏", t.Title), now); err != nil {
			return err
		}
		if err := tx.Model(&model.Thread{}).Where("id = ?", threadID).Updates(map[string]any{
			"tips_total": gorm.Expr("tips_total + ?", uint(amount)),
			"updated_at": now,
		}).Error; err != nil {
			return err
		}
		totalTips = t.TipsTotal + uint(amount)

		var actor model.User
		_ = tx.Select("username").First(&actor, senderID).Error
		return tx.Create(&model.Notification{
			UserID:    t.UserID,
			ActorID:   &senderID,
			Type:      "tip",
			Title:     fmt.Sprintf("%s 打赏了你的主题《%s》%d 铜币", actor.Username, t.Title, amount),
			Link:      fmt.Sprintf("/t/%d", t.ID),
			IsRead:    false,
			CreatedAt: now,
		}).Error
	})
	if err == nil {
		invalidateUnreadCache(ctx, s.rdb, receiverID)
	}
	return totalTips, balance, err
}

// TipReply 在事务中完成回复打赏的铜币转账、回复累计打赏统计更新及站内通知发送。
func (s *CoinService) TipReply(ctx context.Context, senderID, replyID uint64, amount int) (uint, uint, error) {
	if amount <= 0 || amount > 50 {
		return 0, 0, ErrInvalidInput
	}
	now := time.Now()
	var totalTips, balance uint
	var receiverID uint64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var r model.Reply
		if err := tx.Where("id = ? AND deleted_at IS NULL", replyID).First(&r).Error; err != nil {
			return ErrNotFound
		}
		if r.UserID == senderID {
			return fmt.Errorf("%w: 不能给自己打赏", ErrInvalidInput)
		}
		receiverID = r.UserID

		var err error
		balance, err = adjustCoinsTx(tx, senderID, -amount, "tip_out", &r.ID, fmt.Sprintf("打赏 #%d 楼回复", r.FloorNum), now)
		if err != nil {
			return err
		}
		if _, err := adjustCoinsTx(tx, r.UserID, amount, "tip_in", &r.ID, fmt.Sprintf("收到 #%d 楼回复打赏", r.FloorNum), now); err != nil {
			return err
		}
		if err := tx.Model(&model.Reply{}).Where("id = ?", replyID).Updates(map[string]any{
			"tips_total": gorm.Expr("tips_total + ?", uint(amount)),
			"updated_at": now,
		}).Error; err != nil {
			return err
		}
		totalTips = r.TipsTotal + uint(amount)

		var actor model.User
		_ = tx.Select("username").First(&actor, senderID).Error
		return tx.Create(&model.Notification{
			UserID:    r.UserID,
			ActorID:   &senderID,
			Type:      "tip",
			Title:     fmt.Sprintf("%s 打赏了你的 #%d 楼回复 %d 铜币", actor.Username, r.FloorNum, amount),
			Link:      fmt.Sprintf("/t/%d#floor-%d", r.ThreadID, r.FloorNum),
			IsRead:    false,
			CreatedAt: now,
		}).Error
	})
	if err == nil {
		invalidateUnreadCache(ctx, s.rdb, receiverID)
	}
	return totalTips, balance, err
}

// ListMedals 查询所有已上架的社区勋章，并标记当前用户的拥有与佩戴状态。
func (s *CoinService) ListMedals(ctx context.Context, user *model.User) ([]model.Medal, error) {
	var medals []model.Medal
	if err := s.db.WithContext(ctx).Where("is_active = 1").Order("sort_order ASC, id ASC").Find(&medals).Error; err != nil {
		return nil, err
	}
	if user != nil {
		var owned []model.UserMedal
		_ = s.db.WithContext(ctx).Where("user_id = ?", user.ID).Find(&owned).Error
		ownedMap := make(map[uint64]bool, len(owned))
		for _, o := range owned {
			ownedMap[o.MedalID] = true
		}
		for i := range medals {
			medals[i].Owned = ownedMap[medals[i].ID]
			if user.EquippedMedalID != nil && *user.EquippedMedalID == medals[i].ID {
				medals[i].Equipped = true
			}
		}
	}
	return medals, nil
}

// BuyMedal 在事务中扣除铜币购买社区勋章并自动为用户佩戴。
func (s *CoinService) BuyMedal(ctx context.Context, userID, medalID uint64) (uint, error) {
	now := time.Now()
	var balance uint
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var m model.Medal
		if err := tx.Where("id = ? AND is_active = 1", medalID).First(&m).Error; err != nil {
			return ErrNotFound
		}
		var cnt int64
		_ = tx.Model(&model.UserMedal{}).Where("user_id = ? AND medal_id = ?", userID, medalID).Count(&cnt).Error
		if cnt > 0 {
			return fmt.Errorf("%w: 你已拥有该勋章", ErrConflict)
		}
		var err error
		balance, err = adjustCoinsTx(tx, userID, -int(m.Price), "medal", &m.ID, fmt.Sprintf("兑换社区勋章「%s」", m.Name), now)
		if err != nil {
			return err
		}
		if err := tx.Create(&model.UserMedal{UserID: userID, MedalID: medalID, CreatedAt: now}).Error; err != nil {
			return err
		}
		return tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"equipped_medal_id": medalID,
			"updated_at":        now,
		}).Error
	})
	return balance, err
}

// EquipMedal 校验拥有权限后切换或取消用户当前佩戴的社区勋章。
func (s *CoinService) EquipMedal(ctx context.Context, userID uint64, medalID *uint64) error {
	if medalID != nil && *medalID > 0 {
		var cnt int64
		_ = s.db.WithContext(ctx).Model(&model.UserMedal{}).Where("user_id = ? AND medal_id = ?", userID, *medalID).Count(&cnt).Error
		if cnt == 0 {
			return ErrForbidden
		}
	} else {
		medalID = nil
	}
	return s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
		"equipped_medal_id": medalID,
		"updated_at":        time.Now(),
	}).Error
}

// ListActiveShopItems 查询所有已上架的商城道具列表。
func (s *CoinService) ListActiveShopItems(ctx context.Context) []model.ShopItem {
	var items []model.ShopItem
	_ = s.db.WithContext(ctx).Where("is_active = 1").Order("sort_order ASC, id ASC").Find(&items).Error
	return items
}

// getActiveShopItem 按编码获取已上架的商城道具，若不存在或已下架则返回无权限错误。
func (s *CoinService) getActiveShopItem(ctx context.Context, code string) (*model.ShopItem, error) {
	var item model.ShopItem
	if err := s.db.WithContext(ctx).Where("code = ? AND is_active = 1", code).First(&item).Error; err != nil {
		return nil, fmt.Errorf("%w: 该道具当前已下架或不可用", ErrForbidden)
	}
	return &item, nil
}

// BuyCustomRole 校验头衔长度后，在事务中扣除铜币并更新用户的自定义头衔。
func (s *CoinService) BuyCustomRole(ctx context.Context, userID uint64, roleTitle string) (uint, error) {
	item, err := s.getActiveShopItem(ctx, "custom_role")
	if err != nil {
		return 0, err
	}
	minLen := item.ConfigInt("min_len", 2)
	maxLen := item.ConfigInt("max_len", 8)
	roleTitle = strings.TrimSpace(roleTitle)
	if len([]rune(roleTitle)) < minLen || len([]rune(roleTitle)) > maxLen {
		return 0, fmt.Errorf("%w: 头衔长度需为 %d~%d 个字", ErrInvalidInput, minLen, maxLen)
	}
	now := time.Now()
	var balance uint
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		balance, err = adjustCoinsTx(tx, userID, -int(item.Price), "role", nil, fmt.Sprintf("兑换%s「%s」", item.Name, roleTitle), now)
		if err != nil {
			return err
		}
		return tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"role_title": roleTitle,
			"updated_at": now,
		}).Error
	})
	return balance, err
}

// BuyInviteCode 在事务中扣除铜币并为用户生成一枚新的社区邀请码。
func (s *CoinService) BuyInviteCode(ctx context.Context, userID uint64) (string, uint, error) {
	item, err := s.getActiveShopItem(ctx, "invite_code")
	if err != nil {
		return "", 0, err
	}
	prefix := strings.ToUpper(item.ConfigStr("prefix", "KUBBS"))
	now := time.Now()
	code := fmt.Sprintf("%s-%s-%s", prefix, strings.ToUpper(generateToken(2)), strings.ToUpper(generateToken(2)))
	var balance uint

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		balance, err = adjustCoinsTx(tx, userID, -int(item.Price), "invite", nil, fmt.Sprintf("兑换%s %s", item.Name, code), now)
		if err != nil {
			return err
		}
		return tx.Create(&model.InviteCode{
			Code:      code,
			CreatorID: userID,
			CreatedAt: now,
		}).Error
	})
	return code, balance, err
}

const (
	MaxShopPinnedThreads = 3
	ShopPinDuration      = 24 * time.Hour
)

// GetBoostConfig 获取付费置顶道具的置顶时长（小时）与全站最大并发席位数。
func (s *CoinService) GetBoostConfig(ctx context.Context) (hours int, maxSlots int64) {
	item, err := s.getActiveShopItem(ctx, "boost")
	if err != nil {
		return 24, MaxShopPinnedThreads
	}
	return item.ConfigInt("hours", 24), int64(item.ConfigInt("max_slots", MaxShopPinnedThreads))
}

// ActiveShopPinnedCount 统计当前处于有效期内的全站付费置顶主题数量。
func (s *CoinService) ActiveShopPinnedCount(ctx context.Context) int64 {
	var cnt int64
	_ = s.db.WithContext(ctx).Model(&model.Thread{}).
		Where("deleted_at IS NULL AND is_pinned = 1 AND pinned_until IS NOT NULL AND pinned_until > ?", time.Now()).
		Count(&cnt).Error
	return cnt
}

// BoostThread 在事务中清理过期置顶、校验席位上限并扣除铜币，为指定主题设置限时付费置顶。
func (s *CoinService) BoostThread(ctx context.Context, userID, threadID uint64) (uint, error) {
	item, err := s.getActiveShopItem(ctx, "boost")
	if err != nil {
		return 0, err
	}
	pinHours := item.ConfigInt("hours", 24)
	maxSlots := int64(item.ConfigInt("max_slots", MaxShopPinnedThreads))

	now := time.Now()
	var balance uint
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var t model.Thread
		if err := tx.Where("id = ? AND deleted_at IS NULL", threadID).First(&t).Error; err != nil {
			return ErrNotFound
		}
		if t.IsPinned && (t.PinnedUntil == nil || t.PinnedUntil.After(now)) {
			return fmt.Errorf("%w: 该主题已在置顶中，无需重复置顶", ErrConflict)
		}

		_ = tx.Model(&model.Thread{}).
			Where("is_pinned = 1 AND pinned_until IS NOT NULL AND pinned_until <= ?", now).
			Updates(map[string]any{"is_pinned": false, "pinned_until": nil, "updated_at": now}).Error

		var activePins int64
		if err := tx.Model(&model.Thread{}).
			Where("deleted_at IS NULL AND is_pinned = 1 AND pinned_until IS NOT NULL AND pinned_until > ?", now).
			Count(&activePins).Error; err != nil {
			return err
		}
		if activePins >= maxSlots {
			return fmt.Errorf("%w: 全站付费置顶席位已满（最多 %d 个），请等待现有置顶到期后再试", ErrConflict, maxSlots)
		}

		var err error
		balance, err = adjustCoinsTx(tx, userID, -int(item.Price), "boost", &t.ID, fmt.Sprintf("使用%s置顶《%s》(%d小时)", item.Name, t.Title, pinHours), now)
		if err != nil {
			return err
		}
		until := now.Add(time.Duration(pinHours) * time.Hour)
		return tx.Model(&model.Thread{}).Where("id = ?", threadID).Updates(map[string]any{
			"is_pinned":    true,
			"pinned_until": until,
			"bumped_at":    now,
			"updated_at":   now,
		}).Error
	})
	return balance, err
}

// CoinSummary 汇总用户的铜币历史累计收支与当月收支统计。
type CoinSummary struct {
	TotalIncome  int64
	TotalExpense int64
	MonthIncome  int64
	MonthExpense int64
	TotalCount   int64
}

// GetCoinSummary 统计用户的历史及本月铜币收支总额与流水笔数。
func (s *CoinService) GetCoinSummary(ctx context.Context, userID uint64) CoinSummary {
	var res CoinSummary
	if userID == 0 {
		return res
	}
	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	_ = s.db.WithContext(ctx).Model(&model.CoinLog{}).
		Select(
			"COUNT(*) AS total_count, "+
				"COALESCE(SUM(CASE WHEN delta > 0 THEN delta ELSE 0 END), 0) AS total_income, "+
				"COALESCE(SUM(CASE WHEN delta < 0 THEN -delta ELSE 0 END), 0) AS total_expense, "+
				"COALESCE(SUM(CASE WHEN delta > 0 AND created_at >= ? THEN delta ELSE 0 END), 0) AS month_income, "+
				"COALESCE(SUM(CASE WHEN delta < 0 AND created_at >= ? THEN -delta ELSE 0 END), 0) AS month_expense",
			monthStart, monthStart,
		).
		Where("user_id = ?", userID).
		Scan(&res).Error
	return res
}

// ListCoinLogs 按收支方向分页查询用户的铜币变动流水记录及总条数。
func (s *CoinService) ListCoinLogs(ctx context.Context, userID uint64, flow string, page, pageSize int) ([]model.CoinLog, int64) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 50 {
		pageSize = 20
	}
	q := s.db.WithContext(ctx).Model(&model.CoinLog{}).Where("user_id = ?", userID)
	switch flow {
	case "income":
		q = q.Where("delta > 0")
	case "expense":
		q = q.Where("delta < 0")
	}
	var total int64
	_ = q.Count(&total).Error
	var logs []model.CoinLog
	_ = q.Order("id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&logs).Error
	return logs, total
}

// ListUserInviteCodes 查询用户最近生成的最多 5 条邀请码记录。
func (s *CoinService) ListUserInviteCodes(ctx context.Context, userID uint64) []model.InviteCode {
	var codes []model.InviteCode
	_ = s.db.WithContext(ctx).Where("creator_id = ?", userID).Order("id DESC").Limit(5).Find(&codes).Error
	return codes
}
