package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"kubbsv2/internal/model"
)

var (
	ErrNotFound          = errors.New("资源不存在")
	ErrForbidden         = errors.New("无权限执行此操作")
	ErrConflict          = errors.New("操作冲突或已存在")
	ErrInsufficientCoins = errors.New("酷币余额不足")
	ErrInvalidInput      = errors.New("输入参数不合法")
)

// logDBErr 记录非预期数据库错误（跳过 gorm.ErrRecordNotFound）。
func logDBErr(op string, err error, attrs ...any) {
	if err == nil || errors.Is(err, gorm.ErrRecordNotFound) {
		return
	}
	args := append([]any{"op", op, "error", err}, attrs...)
	slog.Warn("db_operation_failed", args...)
}

// logCacheErr 记录非预期 Redis 缓存错误（跳过 redis.Nil）。
func logCacheErr(op string, err error, attrs ...any) {
	if err == nil || errors.Is(err, redis.Nil) {
		return
	}
	args := append([]any{"op", op, "error", err}, attrs...)
	slog.Warn("cache_operation_failed", args...)
}

// IsSafeLocalPath 判断路径是否为安全的站内相对路径（拒绝协议相对路径 //、反斜杠 /\ 与控制字符）。
func IsSafeLocalPath(raw string) bool {
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return false
	}
	if strings.ContainsAny(raw, "\\\r\n\t") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return u.Scheme == "" && u.Host == ""
}

// generateToken 生成指定字节长度的加密安全随机十六进制令牌。
func generateToken(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// userSessionsKey 返回记录指定用户活跃会话 ID 集合的 Redis 键名。
func userSessionsKey(userID uint64) string {
	return fmt.Sprintf("kubbs:user_sess:%d", userID)
}

// revokeUserSessions 清理指定用户在 Redis 中的全部登录会话。
func revokeUserSessions(ctx context.Context, rdb *redis.Client, userID uint64) {
	if rdb == nil || userID == 0 {
		return
	}
	uKey := userSessionsKey(userID)
	sids, err := rdb.SMembers(ctx, uKey).Result()
	logCacheErr("revoke_user_sessions.smembers", err, "user_id", userID)
	keys := make([]string, 0, len(sids)+1)
	keys = append(keys, uKey)
	for _, sid := range sids {
		if sid != "" {
			keys = append(keys, "kubbs:sess:"+sid)
		}
	}
	logCacheErr("revoke_user_sessions.del", rdb.Del(ctx, keys...).Err(), "user_id", userID)
}

// ensureUserCanSpeak 校验发言用户账号存在且未处于禁言或封禁状态。
func ensureUserCanSpeak(ctx context.Context, db *gorm.DB, userID uint64) error {
	if db == nil || userID == 0 {
		return ErrForbidden
	}
	var u model.User
	if err := db.WithContext(ctx).Select("id, status").First(&u, userID).Error; err != nil {
		return ErrNotFound
	}
	if u.IsBanned() {
		return fmt.Errorf("%w: 账号已被封禁", ErrForbidden)
	}
	if u.IsMuted() {
		return fmt.Errorf("%w: 当前账号处于禁言状态，暂不可发表或修改内容", ErrForbidden)
	}
	return nil
}

// startOfLocalDay 返回指定时间在本地时区的当日零点（00:00:00），避免 time.Truncate(24h) 按 UTC 截断造成时区偏移。
func startOfLocalDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// escapeLikeKeyword 转义 SQL LIKE 模式中的 %、_ 与反斜杠通配符，防止用户输入通配符导致全量匹配。
func escapeLikeKeyword(kw string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(kw)
}

// invalidateUnreadCache 清除指定用户的未读通知数量 Redis 缓存。
func invalidateUnreadCache(ctx context.Context, rdb *redis.Client, userID uint64) {
	if rdb == nil || userID == 0 {
		return
	}
	ver, err := rdb.Get(ctx, "kubbs:ann:ver").Int64()
	logCacheErr("invalidate_unread.get_ver", err, "user_id", userID)
	logCacheErr("invalidate_unread.del", rdb.Del(ctx, fmt.Sprintf("kubbs:unread:%d:v%d", userID, ver), fmt.Sprintf("kubbs:unread:%d", userID)).Err(), "user_id", userID)
}

// adjustCoinsTx 在已有数据库事务中原子增减用户酷币余额并写入不可变的酷币流水记录。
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
