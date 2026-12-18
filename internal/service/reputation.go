package service

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"kubbsv2/internal/model"
)

// 原子计算剩余额度并计入本次奖励。点赞按用户和内容在当天去重。
var reserveDailyRep = redis.NewScript(`
local remaining = tonumber(ARGV[1]) - tonumber(redis.call("GET", KEYS[1]) or "0")
if remaining <= 0 then return 0 end
local amount = math.min(remaining, tonumber(ARGV[2]))
if ARGV[4] ~= "" then
  if redis.call("SADD", KEYS[2], ARGV[4]) == 0 then return 0 end
  redis.call("EXPIRE", KEYS[2], ARGV[3])
end
redis.call("INCRBY", KEYS[1], amount)
redis.call("EXPIRE", KEYS[1], ARGV[3])
return amount
`)

// grantReputationTx 在事务内为用户增加威望值；dailyCap > 0 时启用每日常规互动上限限制刷分，升级后自动发送系统通知。
func grantReputationTx(
	ctx context.Context,
	tx *gorm.DB,
	rdb *redis.Client,
	userID uint64,
	delta int,
	dailyCap int,
	now time.Time,
	likeID ...string,
) (leveledUp bool, err error) {
	if delta <= 0 || userID == 0 {
		return false, nil
	}

	actualDelta := delta
	if dailyCap > 0 && rdb != nil {
		key := fmt.Sprintf("kubbs:rep:daily:%s:%d", now.Format("20060102"), userID)
		member := ""
		if len(likeID) > 0 {
			member = likeID[0]
		}
		actualDelta, err = reserveDailyRep.Run(ctx, rdb, []string{key, key + ":likes"}, dailyCap, delta, int(DailyRepCounterTTL/time.Second), member).Int()
		if err != nil || actualDelta == 0 {
			return false, err
		}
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
