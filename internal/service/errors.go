package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"kubbsv2/internal/model"
)

var (
	ErrNotFound          = errors.New("资源不存在")
	ErrForbidden         = errors.New("无权限执行此操作")
	ErrConflict          = errors.New("操作冲突或已存在")
	ErrInsufficientCoins = errors.New("铜币余额不足")
	ErrInvalidInput      = errors.New("输入参数不合法")
)

// generateToken 生成指定字节长度的加密安全随机十六进制令牌。
func generateToken(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// invalidateUnreadCache 清除指定用户的未读通知数量 Redis 缓存。
func invalidateUnreadCache(ctx context.Context, rdb *redis.Client, userID uint64) {
	if rdb == nil || userID == 0 {
		return
	}
	ver, _ := rdb.Get(ctx, "kubbs:ann:ver").Int64()
	_ = rdb.Del(ctx, fmt.Sprintf("kubbs:unread:%d:v%d", userID, ver), fmt.Sprintf("kubbs:unread:%d", userID)).Err()
}

// adjustCoinsTx 在已有数据库事务中原子增减用户铜币余额并写入不可变的铜币流水记录。
func adjustCoinsTx(tx *gorm.DB, userID uint64, delta int, bizType string, bizID *uint64, reason string, now time.Time) (uint, error) {
	if delta < 0 {
		cost := uint(-delta)
		res := tx.Model(&model.User{}).
			Where("id = ? AND coins >= ?", userID, cost).
			Updates(map[string]any{
				"coins":      gorm.Expr("coins - ?", cost),
				"updated_at": now,
			})
		if res.Error != nil {
			return 0, res.Error
		}
		if res.RowsAffected == 0 {
			return 0, ErrInsufficientCoins
		}
	} else if delta > 0 {
		if err := tx.Model(&model.User{}).
			Where("id = ?", userID).
			Updates(map[string]any{
				"coins":      gorm.Expr("coins + ?", uint(delta)),
				"updated_at": now,
			}).Error; err != nil {
			return 0, err
		}
	}

	var u model.User
	if err := tx.Select("coins").First(&u, userID).Error; err != nil {
		return 0, err
	}

	logEntry := model.CoinLog{
		UserID:       userID,
		Delta:        delta,
		BalanceAfter: u.Coins,
		BizType:      bizType,
		BizID:        bizID,
		Reason:       reason,
		CreatedAt:    now,
	}
	if err := tx.Create(&logEntry).Error; err != nil {
		return 0, fmt.Errorf("create coin log: %w", err)
	}
	return u.Coins, nil
}
