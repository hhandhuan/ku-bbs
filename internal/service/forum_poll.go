package service

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"kubbsv2/internal/model"
)

type PollInput struct {
	Title      string   `json:"title"`
	IsMultiple bool     `json:"is_multiple"`
	ExpireDays int      `json:"expire_days"`
	Options    []string `json:"options"`
}

// attachPollFlags 批量查询并回填主题列表是否包含投票的标记位。
func (s *ForumService) attachPollFlags(ctx context.Context, threads []model.Thread) {
	if len(threads) == 0 {
		return
	}
	ids := make([]uint64, len(threads))
	for i, t := range threads {
		ids[i] = t.ID
	}
	var pollThreadIDs []uint64
	logDBErr("poll.attach_flags", s.db.WithContext(ctx).Model(&model.Poll{}).
		Where("thread_id IN ?", ids).
		Pluck("thread_id", &pollThreadIDs).Error)
	if len(pollThreadIDs) == 0 {
		return
	}
	pollSet := make(map[uint64]bool, len(pollThreadIDs))
	for _, tid := range pollThreadIDs {
		pollSet[tid] = true
	}
	for i := range threads {
		threads[i].HasPoll = pollSet[threads[i].ID]
	}
}

// GetThreadPoll 查询主题关联的投票详情、各选项得票占比及指定用户的投票状态。
func (s *ForumService) GetThreadPoll(ctx context.Context, threadID, viewerID uint64) *model.Poll {
	var poll model.Poll
	err := s.db.WithContext(ctx).
		Preload("Options", func(db *gorm.DB) *gorm.DB {
			return db.Order("sort_order ASC, id ASC")
		}).
		Where("thread_id = ?", threadID).
		First(&poll).Error
	if err != nil {
		return nil
	}

	if poll.ExpiresAt != nil && time.Now().After(*poll.ExpiresAt) {
		poll.IsExpired = true
	}

	var totalVotes uint
	for _, opt := range poll.Options {
		totalVotes += opt.VotesCount
	}
	poll.TotalVotes = totalVotes

	selectedMap := make(map[uint64]bool)
	if viewerID > 0 {
		var votes []model.PollVote
		logDBErr("poll.get_user_votes", s.db.WithContext(ctx).Where("poll_id = ? AND user_id = ?", poll.ID, viewerID).Find(&votes).Error, "poll_id", poll.ID)
		if len(votes) > 0 {
			poll.UserVoted = true
			for _, v := range votes {
				selectedMap[v.OptionID] = true
			}
		}
	}

	for i := range poll.Options {
		poll.Options[i].Selected = selectedMap[poll.Options[i].ID]
		if totalVotes > 0 {
			poll.Options[i].Percent = int(poll.Options[i].VotesCount * 100 / totalVotes)
		}
	}
	return &poll
}

// VotePoll 在事务内校验投票截止时间、单多选规则及防重限制后提交投票并累加票数。
func (s *ForumService) VotePoll(ctx context.Context, userID, pollID uint64, optionIDs []uint64) (*model.Poll, error) {
	if len(optionIDs) == 0 {
		return nil, fmt.Errorf("%w: 请至少选择一个投票选项", ErrInvalidInput)
	}

	// 对投票选项 ID 去重
	uniqueIDs := make([]uint64, 0, len(optionIDs))
	seen := make(map[uint64]bool, len(optionIDs))
	for _, id := range optionIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			uniqueIDs = append(uniqueIDs, id)
		}
	}
	if len(uniqueIDs) == 0 {
		return nil, fmt.Errorf("%w: 请至少选择一个有效的投票选项", ErrInvalidInput)
	}

	now := time.Now()
	var threadID uint64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var poll model.Poll
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&poll, pollID).Error; err != nil {
			return ErrNotFound
		}
		threadID = poll.ThreadID
		if _, err := lockVisibleThread(tx.Select("threads.id"), threadID); err != nil {
			return err
		}

		if poll.ExpiresAt != nil && now.After(*poll.ExpiresAt) {
			return fmt.Errorf("%w: 该投票已截止", ErrForbidden)
		}
		if !poll.IsMultiple && len(uniqueIDs) > 1 {
			return fmt.Errorf("%w: 该投票仅限单选", ErrInvalidInput)
		}

		var already int64
		if err := tx.Model(&model.PollVote{}).Where("poll_id = ? AND user_id = ?", pollID, userID).Count(&already).Error; err != nil {
			return err
		}
		if already > 0 {
			return fmt.Errorf("%w: 你已经参与过该投票", ErrConflict)
		}

		var validCount int64
		if err := tx.Model(&model.PollOption{}).Where("poll_id = ? AND id IN ?", pollID, uniqueIDs).Count(&validCount).Error; err != nil {
			return err
		}
		if int(validCount) != len(uniqueIDs) {
			return fmt.Errorf("%w: 包含无效的投票选项", ErrInvalidInput)
		}

		for _, optID := range uniqueIDs {
			if err := tx.Create(&model.PollVote{
				PollID:    pollID,
				OptionID:  optID,
				UserID:    userID,
				CreatedAt: now,
			}).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.PollOption{}).Where("id = ?", optID).
				UpdateColumn("votes_count", gorm.Expr("votes_count + 1")).Error; err != nil {
				return err
			}
		}

		return tx.Model(&model.Poll{}).Where("id = ?", pollID).
			UpdateColumn("total_voters", gorm.Expr("total_voters + 1")).Error
	})
	if err != nil {
		return nil, err
	}
	return s.GetThreadPoll(ctx, threadID, userID), nil
}
