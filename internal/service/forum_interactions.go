package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"kubbsv2/internal/model"
)

// DialogueMessage 描述引用对话链抽屉中的单条楼层数据。
type DialogueMessage struct {
	ID              uint64 `json:"id"`
	FloorNum        uint   `json:"floor_num"`
	QuoteFloorNum   uint   `json:"quote_floor_num,omitempty"`
	AuthorUsername  string `json:"author_username"`
	AuthorAvatarURL string `json:"author_avatar_url"`
	IsOP            bool   `json:"is_op"`
	Deleted         bool   `json:"deleted"`
	ContentHTML     string `json:"content_html,omitempty"`
	CreatedAtText   string `json:"created_at_text"`
	IsCurrent       bool   `json:"is_current"`
}

// MeTooResult 返回“同问 / 追加悬赏”操作后的最新聚合状态。
type MeTooResult struct {
	MeTooed     bool  `json:"me_tooed"`
	MeTooCount  int64 `json:"me_too_count"`
	BountyCoins uint  `json:"bounty_coins"`
	AddedCoins  uint  `json:"added_coins"`
	Balance     uint  `json:"balance"`
}

func isAllowedBoostCoins(coins uint) bool {
	switch coins {
	case 0, 5, 10, 20, 50:
		return true
	default:
		return false
	}
}

// AttachThreadPageInteractions 批量装配主题详情页的同问状态与回复引用对话标记，避免 N+1 查询。
func (s *ForumService) AttachThreadPageInteractions(ctx context.Context, thread *model.Thread, replies []model.Reply, viewerID uint64) {
	if thread == nil {
		return
	}

	// 1. 主题同问统计与当前用户状态
	var meTooCount int64
	_ = s.db.WithContext(ctx).Model(&model.ThreadMeToo{}).Where("thread_id = ?", thread.ID).Count(&meTooCount).Error
	thread.MeTooCount = meTooCount
	if viewerID > 0 {
		var mt model.ThreadMeToo
		if err := s.db.WithContext(ctx).Where("thread_id = ? AND user_id = ?", thread.ID, viewerID).First(&mt).Error; err == nil {
			thread.MeTooed = true
			thread.MeTooCoins = mt.AddedCoins
		}
	}

	if len(replies) == 0 {
		return
	}

	// 2. 批量标记参与引用对话的回复（本身引用了别人，或被本帖其他楼层引用）
	allReplyIDs := make([]uint64, len(replies))
	for i, r := range replies {
		allReplyIDs[i] = r.ID
	}
	var quotedParentIDs []uint64
	_ = s.db.WithContext(ctx).Model(&model.Reply{}).
		Distinct("quote_reply_id").
		Where("thread_id = ? AND quote_reply_id IN ?", thread.ID, allReplyIDs).
		Pluck("quote_reply_id", &quotedParentIDs).Error
	quotedSet := make(map[uint64]bool, len(quotedParentIDs))
	for _, pid := range quotedParentIDs {
		quotedSet[pid] = true
	}
	for i := range replies {
		if replies[i].DeletedAt != nil {
			continue
		}
		if (replies[i].QuoteReplyID != nil && *replies[i].QuoteReplyID > 0) || quotedSet[replies[i].ID] {
			replies[i].HasDialogue = true
		}
	}
}

// ToggleThreadMeToo 处理“同问”切换与顺手追加悬赏，采纳最佳答案时会自动通知同问用户。
func (s *ForumService) ToggleThreadMeToo(ctx context.Context, userID, threadID uint64, addCoins uint) (*MeTooResult, error) {
	if !isAllowedBoostCoins(addCoins) {
		return nil, fmt.Errorf("%w: 追加悬赏仅支持 5 / 10 / 20 / 50 酷币", ErrInvalidInput)
	}

	now := time.Now()
	var res MeTooResult
	var authorID uint64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var t model.Thread
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Preload("Board").
			Where("id = ? AND deleted_at IS NULL", threadID).First(&t).Error; err != nil {
			return ErrNotFound
		}
		if t.Board.ID == 0 || t.Board.IsHidden {
			return ErrNotFound
		}
		if t.UserID == userID {
			return fmt.Errorf("%w: 楼主无需对自己点击同问", ErrInvalidInput)
		}
		if t.IsLocked {
			return fmt.Errorf("%w: 该主题已锁定，暂不可操作", ErrForbidden)
		}
		if t.AcceptedReplyID != nil || t.BountyPaid {
			return fmt.Errorf("%w: 该主题已有最佳答案，无需再同问或追加悬赏", ErrConflict)
		}

		var existing model.ThreadMeToo
		findErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("thread_id = ? AND user_id = ?", t.ID, userID).First(&existing).Error
		exists := findErr == nil
		if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return findErr
		}

		if addCoins == 0 {
			if exists {
				if existing.AddedCoins > 0 {
					return fmt.Errorf("%w: 你已为该帖追加过 %d 酷币悬赏，不可取消同问", ErrConflict, existing.AddedCoins)
				}
				if err := tx.Delete(&existing).Error; err != nil {
					return err
				}
				res.MeTooed = false
				res.AddedCoins = 0
			} else {
				if err := tx.Create(&model.ThreadMeToo{
					ThreadID:   t.ID,
					UserID:     userID,
					AddedCoins: 0,
					CreatedAt:  now,
				}).Error; err != nil {
					return err
				}
				res.MeTooed = true
				res.AddedCoins = 0
			}
			res.BountyCoins = t.BountyCoins
		} else {
			bal, err := adjustCoinsTx(tx, userID, -int(addCoins), "bounty_boost", &t.ID, fmt.Sprintf("同问并追加《%s》悬赏酷币", t.Title), now)
			if err != nil {
				return err
			}
			res.Balance = bal
			newBounty := t.BountyCoins + addCoins
			if err := tx.Model(&model.Thread{}).Where("id = ?", t.ID).Updates(map[string]any{
				"bounty_coins": newBounty,
				"updated_at":   now,
			}).Error; err != nil {
				return err
			}
			if exists {
				newAdded := existing.AddedCoins + addCoins
				if err := tx.Model(&model.ThreadMeToo{}).Where("id = ?", existing.ID).Update("added_coins", newAdded).Error; err != nil {
					return err
				}
				res.AddedCoins = newAdded
			} else {
				if err := tx.Create(&model.ThreadMeToo{
					ThreadID:   t.ID,
					UserID:     userID,
					AddedCoins: addCoins,
					CreatedAt:  now,
				}).Error; err != nil {
					return err
				}
				res.AddedCoins = addCoins
			}
			res.MeTooed = true
			res.BountyCoins = newBounty

			var actor model.User
			_ = tx.Select("username").Where("id = ?", userID).First(&actor).Error
			authorID = t.UserID
			_ = tx.Create(&model.Notification{
				UserID:    t.UserID,
				ActorID:   &userID,
				Type:      "bounty",
				Title:     fmt.Sprintf("%s 同问了《%s》并追加 +%d 悬赏酷币", actor.Username, t.Title, addCoins),
				Content:   fmt.Sprintf("当前悬赏池已累计 %d 酷币，采纳最佳答案后将自动发放给答主并通知同问坛友。", newBounty),
				Link:      fmt.Sprintf("/t/%d", t.ID),
				IsRead:    false,
				CreatedAt: now,
			}).Error
		}

		return tx.Model(&model.ThreadMeToo{}).Where("thread_id = ?", t.ID).Count(&res.MeTooCount).Error
	})
	if err != nil {
		return nil, err
	}
	if authorID > 0 {
		invalidateUnreadCache(ctx, s.rdb, authorID)
	}
	return &res, nil
}

// GetReplyDialogueChain 沿着 quote_reply_id 向上回溯根回复并向下收集关联引用回复，按楼层顺序返回完整对话链。
func (s *ForumService) GetReplyDialogueChain(ctx context.Context, replyID uint64) (uint64, []DialogueMessage, error) {
	var target model.Reply
	if err := s.db.WithContext(ctx).Where("id = ?", replyID).First(&target).Error; err != nil {
		return 0, nil, ErrNotFound
	}
	var thread model.Thread
	if err := s.db.WithContext(ctx).
		Joins("JOIN boards ON boards.id = threads.board_id AND boards.is_hidden = 0").
		Where("threads.id = ? AND threads.deleted_at IS NULL", target.ThreadID).
		First(&thread).Error; err != nil {
		return 0, nil, ErrNotFound
	}

	// 1. 向上追溯到最早的根回复（最多 20 层，防止异常数据死循环）
	root := target
	visitedUp := map[uint64]bool{root.ID: true}
	for depth := 0; depth < 20 && root.QuoteReplyID != nil && *root.QuoteReplyID > 0; depth++ {
		pid := *root.QuoteReplyID
		if visitedUp[pid] {
			break
		}
		var parent model.Reply
		if err := s.db.WithContext(ctx).Where("id = ? AND thread_id = ?", pid, thread.ID).First(&parent).Error; err != nil {
			break
		}
		visitedUp[parent.ID] = true
		root = parent
	}

	// 2. 从根回复向下广度收集整条关联对话链（上限 30 条）
	const maxChainLen = 30
	collected := make([]model.Reply, 0, 8)
	seen := map[uint64]bool{root.ID: true}
	queue := []uint64{root.ID}

	var rootFull model.Reply
	if err := s.db.WithContext(ctx).Preload("Author").Where("id = ?", root.ID).First(&rootFull).Error; err == nil {
		collected = append(collected, rootFull)
	}

	for len(queue) > 0 && len(collected) < maxChainLen {
		batch := queue
		queue = nil
		var children []model.Reply
		if err := s.db.WithContext(ctx).
			Preload("Author").
			Where("thread_id = ? AND quote_reply_id IN ?", thread.ID, batch).
			Order("floor_num ASC").
			Limit(maxChainLen - len(collected)).
			Find(&children).Error; err != nil {
			break
		}
		for _, ch := range children {
			if seen[ch.ID] {
				continue
			}
			seen[ch.ID] = true
			collected = append(collected, ch)
			queue = append(queue, ch.ID)
			if len(collected) >= maxChainLen {
				break
			}
		}
	}

	sort.Slice(collected, func(i, j int) bool {
		return collected[i].FloorNum < collected[j].FloorNum
	})

	floorByID := make(map[uint64]uint, len(collected))
	for _, r := range collected {
		floorByID[r.ID] = r.FloorNum
	}

	messages := make([]DialogueMessage, 0, len(collected))
	for _, r := range collected {
		msg := DialogueMessage{
			ID:              r.ID,
			FloorNum:        r.FloorNum,
			AuthorUsername:  r.Author.Username,
			AuthorAvatarURL: r.Author.AvatarURL(),
			IsOP:            r.UserID == thread.UserID,
			Deleted:         r.DeletedAt != nil,
			CreatedAtText:   formatRelativeTime(r.CreatedAt),
			IsCurrent:       r.ID == replyID,
		}
		if r.QuoteReplyID != nil {
			msg.QuoteFloorNum = floorByID[*r.QuoteReplyID]
		}
		if r.DeletedAt == nil {
			msg.ContentHTML = r.ContentHTML
		}
		messages = append(messages, msg)
	}
	return thread.ID, messages, nil
}

func formatRelativeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	diff := time.Since(t)
	switch {
	case diff < time.Minute:
		return "刚刚"
	case diff < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(diff.Minutes()))
	case diff < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(diff.Hours()))
	case diff < 48*time.Hour:
		return "昨天 " + t.Format("15:04")
	default:
		return t.Format("2006-01-02 15:04")
	}
}
