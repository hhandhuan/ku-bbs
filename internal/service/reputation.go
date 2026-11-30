package service

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"kubbsv2/internal/model"
)

const DailyReputationCap = 50

// grantReputationTx 在事务内为用户增加威望值，启用每日上限时通过 Redis 限制常规互动刷分，升级后自动发送系统通知。
func grantReputationTx(
	ctx context.Context,
	tx *gorm.DB,
	rdb *redis.Client,
	userID uint64,
	delta int,
	applyDailyCap bool,
	now time.Time,
) (leveledUp bool, err error) {
	if delta <= 0 || userID == 0 {
		return false, nil
	}

	actualDelta := delta
	if applyDailyCap && rdb != nil {
		key := fmt.Sprintf("kubbs:rep:daily:%s:%d", now.Format("20060102"), userID)
		cur, _ := rdb.Get(ctx, key).Int()
		if cur >= DailyReputationCap {
			return false, nil
		}
		if cur+actualDelta > DailyReputationCap {
			actualDelta = DailyReputationCap - cur
		}
		if actualDelta <= 0 {
			return false, nil
		}
		pipe := rdb.Pipeline()
		pipe.IncrBy(ctx, key, int64(actualDelta))
		pipe.Expire(ctx, key, 36*time.Hour)
		_, _ = pipe.Exec(ctx)
	}

	var u model.User
	if err := tx.Select("id, reputation").First(&u, userID).Error; err != nil {
		return false, err
	}

	oldLevel := model.LevelForReputation(u.Reputation)
	newRep := u.Reputation + uint(actualDelta)
	newLevel := model.LevelForReputation(newRep)

	if err := tx.Model(&model.User{}).Where("id = ?", userID).
		UpdateColumn("reputation", gorm.Expr("reputation + ?", uint(actualDelta))).Error; err != nil {
		return false, err
	}

	if newLevel.Level > oldLevel.Level {
		title := fmt.Sprintf("恭喜晋升为 LV%d %s！", newLevel.Level, newLevel.Name)
		content := fmt.Sprintf(
			"你的社区威望已达到 %d，成功从 LV%d %s 晋升为 LV%d %s。\n当前等级权益：%s。",
			newRep, oldLevel.Level, oldLevel.Name, newLevel.Level, newLevel.Name, newLevel.PerkSummary(),
		)
		if err := tx.Create(&model.Notification{
			UserID:    userID,
			Type:      "system",
			Title:     title,
			Content:   content,
			Link:      "/profile",
			IsRead:    false,
			CreatedAt: now,
		}).Error; err != nil {
			return false, err
		}
		return true, nil
	}
	return false, nil
}
