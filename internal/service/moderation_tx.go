package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"kubbsv2/internal/model"
)

// softDeleteThreadTx 在事务中软删除主题、退还未结算的托管悬赏酷币并扣减所属版块的主题计数。
func softDeleteThreadTx(tx *gorm.DB, thread *model.Thread, refundReason string, now time.Time) error {
	// 采纳与删除共用主题行锁，退款必须依据锁内读取的最新悬赏状态。
	var t model.Thread
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND deleted_at IS NULL", thread.ID).First(&t).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}
	if t.BoardID != thread.BoardID {
		return fmt.Errorf("%w: 主题版块已变更，请刷新后重试", ErrConflict)
	}
	updates := map[string]any{
		"deleted_at": now,
		"updated_at": now,
	}
	if t.BountyCoins > 0 && !t.BountyPaid {
		if refundReason == "" {
			refundReason = fmt.Sprintf("下架未结悬赏主题《%s》退还酷币", t.Title)
		}
		// 先按追加记录退还同问出资人，再将剩余悬赏退还楼主
		var boosters []model.ThreadMeToo
		if err := tx.Where("thread_id = ? AND added_coins > 0", t.ID).Find(&boosters).Error; err != nil {
			return err
		}
		var boostedTotal uint
		for _, b := range boosters {
			boostedTotal += b.AddedCoins
			if _, err := adjustCoinsTx(tx, b.UserID, int(b.AddedCoins), "bounty_refund", &t.ID, fmt.Sprintf("下架未结悬赏主题《%s》退还追加酷币", t.Title), now); err != nil {
				return err
			}
		}
		if len(boosters) > 0 {
			if err := tx.Model(&model.ThreadMeToo{}).Where("thread_id = ? AND added_coins > 0", t.ID).Update("added_coins", 0).Error; err != nil {
				return err
			}
		}
		if t.BountyCoins > boostedTotal {
			authorRefund := t.BountyCoins - boostedTotal
			if _, err := adjustCoinsTx(tx, t.UserID, int(authorRefund), "bounty_refund", &t.ID, refundReason, now); err != nil {
				return err
			}
		}
		updates["bounty_coins"] = 0
		updates["bounty_paid"] = false
	}
	if err := tx.Model(&model.Thread{}).Where("id = ?", t.ID).Updates(updates).Error; err != nil {
		return err
	}
	return tx.Model(&model.Board{}).
		Where("id = ? AND topics_count > 0", t.BoardID).
		UpdateColumn("topics_count", gorm.Expr("topics_count - 1")).Error
}

// softDeleteReplyTx 在事务中软删除回复、扣减主题回复数并清除关联的最佳答案标记。
func softDeleteReplyTx(tx *gorm.DB, r *model.Reply, now time.Time) error {
	res := tx.Model(&model.Reply{}).Where("id = ? AND deleted_at IS NULL", r.ID).Updates(map[string]any{
		"deleted_at": now,
		"updated_at": now,
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return nil
	}
	if err := tx.Model(&model.Thread{}).
		Where("id = ? AND replies_count > 0", r.ThreadID).
		UpdateColumn("replies_count", gorm.Expr("replies_count - 1")).Error; err != nil {
		return err
	}
	return tx.Model(&model.Thread{}).
		Where("id = ? AND accepted_reply_id = ?", r.ThreadID, r.ID).
		Update("accepted_reply_id", nil).Error
}

// purgeThreadTx 在事务中彻底物理清除已软删除的主题及其全部关联回复、点赞、收藏、投票与主页置顶引用。
func purgeThreadTx(tx *gorm.DB, threadID uint64) error {
	var replyIDs []uint64
	if err := tx.Model(&model.Reply{}).Where("thread_id = ?", threadID).Pluck("id", &replyIDs).Error; err != nil {
		return err
	}
	if len(replyIDs) > 0 {
		if err := tx.Where("reply_id IN ?", replyIDs).Delete(&model.ReplyLike{}).Error; err != nil {
			return err
		}
	}
	if err := tx.Where("thread_id = ?", threadID).Delete(&model.Reply{}).Error; err != nil {
		return err
	}

	var pollIDs []uint64
	if err := tx.Model(&model.Poll{}).Where("thread_id = ?", threadID).Pluck("id", &pollIDs).Error; err != nil {
		return err
	}
	if len(pollIDs) > 0 {
		if err := tx.Where("poll_id IN ?", pollIDs).Delete(&model.PollVote{}).Error; err != nil {
			return err
		}
		if err := tx.Where("poll_id IN ?", pollIDs).Delete(&model.PollOption{}).Error; err != nil {
			return err
		}
		if err := tx.Where("id IN ?", pollIDs).Delete(&model.Poll{}).Error; err != nil {
			return err
		}
	}

	if err := tx.Where("thread_id = ?", threadID).Delete(&model.ThreadLike{}).Error; err != nil {
		return err
	}
	if err := tx.Where("thread_id = ?", threadID).Delete(&model.Bookmark{}).Error; err != nil {
		return err
	}
	if err := tx.Where("thread_id = ?", threadID).Delete(&model.ThreadUnlock{}).Error; err != nil {
		return err
	}
	if err := tx.Where("thread_id = ?", threadID).Delete(&model.ThreadMeToo{}).Error; err != nil {
		return err
	}
	if err := tx.Model(&model.User{}).Where("pinned_thread_id = ?", threadID).Update("pinned_thread_id", nil).Error; err != nil {
		return err
	}

	return tx.Where("id = ?", threadID).Delete(&model.Thread{}).Error
}

const (
	hotThreadsCacheKey = "kubbs:cache:hot_threads"
	activeAdsCacheKey  = "kubbs:cache:active_ads"
)

// invalidateForumMetaCaches 统一清理统计概览、热门标签与热门主题的 Redis 缓存。
func invalidateForumMetaCaches(ctx context.Context, rdb *redis.Client) {
	if rdb == nil {
		return
	}
	_ = rdb.Del(ctx, "kubbs:cache:stats", hotTagsCacheKey, hotThreadsCacheKey).Err()
}
