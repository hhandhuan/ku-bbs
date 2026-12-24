package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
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

// NewCoinService 创建并返回酷币与签到服务实例。
func NewCoinService(db *gorm.DB, rdb *redis.Client, siteSvc *SiteService) *CoinService {
	return &CoinService{db: db, rdb: rdb, siteSvc: siteSvc}
}

// checkinBitmapKeyFor 返回指定日期对应的 Redis 签到 Bitmap 键名。
func checkinBitmapKeyFor(t time.Time) string {
	return "kubbs:checkin:" + t.Format("20060102")
}

// 连签天数按日期滚动保存，历史 Bitmap 到期不影响后续累计。
// 上线过渡期没有累计值时，用仍保留的 Bitmap 补算。
func (s *CoinService) checkinStreak(ctx context.Context, userID uint64, day time.Time) (int, error) {
	key := checkinBitmapKeyFor(day)
	n, err := s.rdb.HGet(ctx, key+":streak", strconv.FormatUint(userID, 10)).Int()
	if !errors.Is(err, redis.Nil) {
		return n, err
	}
	for d := 0; d <= int(CheckinBitmapRetention/(24*time.Hour)); d++ {
		bit, err := s.rdb.GetBit(ctx, checkinBitmapKeyFor(day.AddDate(0, 0, -d)), int64(userID)).Result()
		if err != nil {
			return 0, err
		}
		if bit == 0 {
			break
		}
		n++
	}
	return n, nil
}

// CheckinStatus 查询用户今日签到状态、全站今日签到总人数以及用户连续签到天数。
func (s *CoinService) CheckinStatus(ctx context.Context, userID uint64) (bool, int64, int) {
	now := time.Now()
	key := checkinBitmapKeyFor(now)
	count, _ := s.rdb.BitCount(ctx, key, nil).Result()
	if userID == 0 {
		return false, count, 0
	}
	bit, _ := s.rdb.GetBit(ctx, key, int64(userID)).Result()
	checkedIn := bit == 1
	if !checkedIn {
		now = now.AddDate(0, 0, -1)
	}
	streak, err := s.checkinStreak(ctx, userID, now)
	if err != nil {
		return checkedIn, count, 0
	}
	return checkedIn, count, streak
}

// CheckIn 处理用户每日签到，通过 Redis Bitmap 防重，在事务中发放酷币、连签奖励与威望。
func (s *CoinService) CheckIn(ctx context.Context, userID uint64) (int64, uint, int, int, error) {
	now := time.Now()
	key := checkinBitmapKeyFor(now)
	previous, err := s.checkinStreak(ctx, userID, now.AddDate(0, 0, -1))
	if err != nil {
		return 0, 0, 0, 0, err
	}
	streak := previous + 1
	prev, err := s.rdb.SetBit(ctx, key, int64(userID), 1).Result()
	if err != nil {
		return 0, 0, 0, 0, err
	}
	if prev == 1 {
		return 0, 0, 0, 0, fmt.Errorf("%w: 今日已经签到过了", ErrConflict)
	}

	field := strconv.FormatUint(userID, 10)
	rollback := func(cause error) error {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_, err := s.rdb.TxPipelined(cleanup, func(p redis.Pipeliner) error {
			p.SetBit(cleanup, key, int64(userID), 0)
			p.HDel(cleanup, key+":streak", field)
			return nil
		})
		return errors.Join(cause, err)
	}
	_, err = s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.Expire(ctx, key, CheckinBitmapRetention)
		p.HSet(ctx, key+":streak", field, streak)
		p.Expire(ctx, key+":streak", 72*time.Hour)
		return nil
	})
	if err != nil {
		return 0, 0, 0, 0, rollback(err)
	}
	cfg := s.siteSvc.GetConfig(ctx)
	bonus := 0
	if streak > 0 && streak%7 == 0 && cfg.Streak7Bonus > 0 {
		bonus = cfg.Streak7Bonus
	}

	var balance uint
	var leveledUp bool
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
		leveledUp, txErr = grantReputationTx(ctx, tx, s.rdb, userID, cfg.CheckinRep, 0, now)
		return txErr
	})
	if err != nil {
		return 0, 0, 0, 0, rollback(err)
	}
	if leveledUp {
		invalidateUnreadCache(ctx, s.rdb, userID)
	}
	count, _ := s.rdb.BitCount(ctx, key, nil).Result()
	return count, balance, streak, bonus, nil
}

// UnlockThreadContent 校验主题付费隐藏块价格后，在事务中扣除购买者酷币、记录解锁凭据并全额转入作者账户。
func (s *CoinService) UnlockThreadContent(ctx context.Context, buyerID, threadID uint64, confirmedPrice uint) (uint, uint, error) {
	now := time.Now()
	var balance, price uint
	var authorID uint64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		t, err := lockVisibleThread(tx, threadID)
		if err != nil {
			return err
		}
		price = ExtractThreadUnlockPrice(t.ContentMD)
		if price == 0 {
			return fmt.Errorf("%w: 该主题不含需酷币解锁的隐藏内容", ErrInvalidInput)
		}
		if price != confirmedPrice {
			return fmt.Errorf("%w: 解锁价格已变更为 %d 酷币，未扣款，请刷新页面后重新确认", ErrConflict, price)
		}
		if t.UserID == buyerID {
			return fmt.Errorf("%w: 作者本人可直接查看，无需重复解锁", ErrInvalidInput)
		}
		authorID = t.UserID

		var existed int64
		if err := tx.Model(&model.ThreadUnlock{}).Where("user_id = ? AND thread_id = ?", buyerID, threadID).Count(&existed).Error; err != nil {
			return err
		}
		if existed > 0 {
			return fmt.Errorf("%w: 你已解锁过该主题隐藏内容，刷新即可查看", ErrConflict)
		}

		if err := tx.Create(&model.ThreadUnlock{
			UserID:    buyerID,
			ThreadID:  threadID,
			AuthorID:  authorID,
			Coins:     price,
			CreatedAt: now,
		}).Error; err != nil {
			return err
		}

		balance, err = adjustCoinsTx(tx, buyerID, -int(price), "unlock_out", &t.ID, fmt.Sprintf("解锁主题《%s》隐藏内容", t.Title), now)
		if err != nil {
			return err
		}
		if _, err := adjustCoinsTx(tx, authorID, int(price), "unlock_in", &t.ID, fmt.Sprintf("主题《%s》隐藏内容售出收益", t.Title), now); err != nil {
			return err
		}

		var buyer model.User
		if err := tx.Select("username").First(&buyer, buyerID).Error; err != nil {
			return err
		}
		return tx.Create(&model.Notification{
			UserID:    authorID,
			ActorID:   &buyerID,
			Type:      "tip",
			Title:     fmt.Sprintf("%s 支付 %d 酷币解锁了你的主题《%s》隐藏内容", buyer.Username, price, t.Title),
			Link:      fmt.Sprintf("/t/%d", t.ID),
			IsRead:    false,
			CreatedAt: now,
		}).Error
	})
	if err == nil {
		invalidateUnreadCache(ctx, s.rdb, authorID)
	}
	return balance, price, err
}

// TipThread 在事务中完成主题打赏的酷币转账、主题累计打赏统计更新及站内通知发送。
func (s *CoinService) TipThread(ctx context.Context, senderID, threadID uint64, amount int) (uint, uint, error) {
	if !model.IsValidThreadTipTier(amount) {
		return 0, 0, fmt.Errorf("%w: 打赏金额仅支持 5 / 10 / 20 酷币", ErrInvalidInput)
	}
	now := time.Now()
	var totalTips, balance uint
	var receiverID uint64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		t, err := lockVisibleThread(tx, threadID)
		if err != nil {
			return err
		}
		if t.UserID == senderID {
			return fmt.Errorf("%w: 不能给自己发布的主题打赏", ErrInvalidInput)
		}
		receiverID = t.UserID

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
		if err := tx.Select("username").First(&actor, senderID).Error; err != nil {
			return err
		}
		return tx.Create(&model.Notification{
			UserID:    t.UserID,
			ActorID:   &senderID,
			Type:      "tip",
			Title:     fmt.Sprintf("%s 打赏了你的主题《%s》%d 酷币", actor.Username, t.Title, amount),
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

// TipReply 在事务中完成回复打赏的酷币转账、回复累计打赏统计更新及站内通知发送。
func (s *CoinService) TipReply(ctx context.Context, senderID, replyID uint64, amount int) (uint, uint, error) {
	if amount <= 0 || amount > model.MaxReplyTipCoins {
		return 0, 0, fmt.Errorf("%w: 单次回复打赏金额需在 1~%d 酷币之间", ErrInvalidInput, model.MaxReplyTipCoins)
	}
	now := time.Now()
	var totalTips, balance uint
	var receiverID uint64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r, err := lockVisibleReply(tx, replyID)
		if err != nil {
			return err
		}
		if r.UserID == senderID {
			return fmt.Errorf("%w: 不能给自己打赏", ErrInvalidInput)
		}
		receiverID = r.UserID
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
		if err := tx.Select("username").First(&actor, senderID).Error; err != nil {
			return err
		}
		return tx.Create(&model.Notification{
			UserID:    r.UserID,
			ActorID:   &senderID,
			Type:      "tip",
			Title:     fmt.Sprintf("%s 打赏了你的 #%d 楼回复 %d 酷币", actor.Username, r.FloorNum, amount),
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

// CoinSummary 汇总用户的酷币历史累计收支与当月收支统计。
type CoinSummary struct {
	TotalIncome  int64
	TotalExpense int64
	MonthIncome  int64
	MonthExpense int64
	TotalCount   int64
}

// GetCoinSummary 统计用户的历史及本月酷币收支总额与流水笔数。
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

// ListCoinLogs 按收支方向分页查询用户的酷币变动流水记录及总条数。
func (s *CoinService) ListCoinLogs(ctx context.Context, userID uint64, flow string, page, pageSize int) ([]model.CoinLog, int64) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > model.MaxListPageSize {
		pageSize = 20
	}
	q := s.db.WithContext(ctx).Model(&model.CoinLog{}).Where("user_id = ? AND delta <> 0", userID)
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
