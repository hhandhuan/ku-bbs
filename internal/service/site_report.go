package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"kubbsv2/internal/model"
)

// ---------- Content Reports ----------

// CreateReport 校验举报目标存在性与防重规则后提交一条内容举报记录。
func (s *SiteService) CreateReport(ctx context.Context, reporterID uint64, targetType string, targetID uint64, reason, detail string) error {
	if targetType != "thread" && targetType != "reply" {
		return fmt.Errorf("%w: 无效的举报类型", ErrInvalidInput)
	}
	reason = strings.TrimSpace(reason)
	detail = strings.TrimSpace(detail)
	if reason == "" {
		return fmt.Errorf("%w: 请选择举报原因", ErrInvalidInput)
	}
	if len([]rune(detail)) > model.MaxReportDetailRunes {
		detail = string([]rune(detail)[:model.MaxReportDetailRunes])
	}

	// Verify target exists
	if targetType == "thread" {
		var cnt int64
		_ = s.db.WithContext(ctx).Model(&model.Thread{}).Where("id = ? AND deleted_at IS NULL", targetID).Count(&cnt).Error
		if cnt == 0 {
			return ErrNotFound
		}
	} else {
		var cnt int64
		_ = s.db.WithContext(ctx).Model(&model.Reply{}).Where("id = ? AND deleted_at IS NULL", targetID).Count(&cnt).Error
		if cnt == 0 {
			return ErrNotFound
		}
	}

	// Prevent duplicate pending report by the same user
	var dup int64
	_ = s.db.WithContext(ctx).Model(&model.Report{}).
		Where("reporter_id = ? AND target_type = ? AND target_id = ? AND status = 0", reporterID, targetType, targetID).
		Count(&dup).Error
	if dup > 0 {
		return fmt.Errorf("%w: 你已举报过该内容，请耐心等待版主处理", ErrConflict)
	}

	return s.db.WithContext(ctx).Create(&model.Report{
		ReporterID: reporterID,
		TargetType: targetType,
		TargetID:   targetID,
		Reason:     reason,
		Detail:     detail,
		Status:     0,
		CreatedAt:  time.Now(),
	}).Error
}

// PendingReportCount 统计当前待处理的内容举报数量。
func (s *SiteService) PendingReportCount(ctx context.Context) int64 {
	var cnt int64
	if s.db != nil {
		_ = s.db.WithContext(ctx).Model(&model.Report{}).Where("status = 0").Count(&cnt).Error
	}
	return cnt
}

// GetReportCounts 汇总待处理、已处理及全部举报记录条数。
func (s *SiteService) GetReportCounts(ctx context.Context) (pending, handled, total int64) {
	if s.db == nil {
		return 0, 0, 0
	}
	_ = s.db.WithContext(ctx).Model(&model.Report{}).Where("status = 0").Count(&pending).Error
	_ = s.db.WithContext(ctx).Model(&model.Report{}).Where("status <> 0").Count(&handled).Error
	total = pending + handled
	return
}

// ListReports 按处理状态查询最近举报记录，并批量补全被举报主题或回复的摘要与跳转链接。
func (s *SiteService) ListReports(ctx context.Context, statusFilter string) []model.Report {
	q := s.db.WithContext(ctx).Preload("Reporter").Order("status ASC, id DESC").Limit(100)
	switch statusFilter {
	case "pending":
		q = q.Where("status = 0")
	case "handled":
		q = q.Where("status <> 0")
	}
	var list []model.Report
	_ = q.Find(&list).Error
	if len(list) == 0 {
		return list
	}

	threadIDs := make([]uint64, 0)
	replyIDs := make([]uint64, 0)
	for _, rep := range list {
		if rep.TargetType == "thread" {
			threadIDs = append(threadIDs, rep.TargetID)
		} else {
			replyIDs = append(replyIDs, rep.TargetID)
		}
	}

	threadMap := make(map[uint64]model.Thread, len(threadIDs))
	if len(threadIDs) > 0 {
		var threads []model.Thread
		_ = s.db.WithContext(ctx).Select("id, title, deleted_at").Where("id IN ?", threadIDs).Find(&threads).Error
		for _, t := range threads {
			threadMap[t.ID] = t
		}
	}

	replyMap := make(map[uint64]model.Reply, len(replyIDs))
	if len(replyIDs) > 0 {
		var replies []model.Reply
		_ = s.db.WithContext(ctx).Select("id, thread_id, floor_num, content_md, deleted_at").Where("id IN ?", replyIDs).Find(&replies).Error
		for _, r := range replies {
			replyMap[r.ID] = r
		}
	}

	for i := range list {
		if list[i].TargetType == "thread" {
			if t, ok := threadMap[list[i].TargetID]; ok {
				list[i].TargetSummary = t.Title
				if t.DeletedAt != nil {
					list[i].TargetSummary += "（已删除）"
				}
				list[i].TargetLink = fmt.Sprintf("/t/%d", t.ID)
			} else {
				list[i].TargetSummary = fmt.Sprintf("主题 #%d", list[i].TargetID)
			}
		} else {
			if r, ok := replyMap[list[i].TargetID]; ok {
				runes := []rune(strings.ReplaceAll(r.ContentMD, "\n", " "))
				if len(runes) > 60 {
					runes = append(runes[:60], []rune("...")...)
				}
				list[i].TargetSummary = fmt.Sprintf("#%d楼：%s", r.FloorNum, string(runes))
				if r.DeletedAt != nil {
					list[i].TargetSummary += "（已删除）"
				}
				list[i].TargetLink = fmt.Sprintf("/t/%d?floor=%d#floor-%d", r.ThreadID, r.FloorNum, r.FloorNum)
			} else {
				list[i].TargetSummary = fmt.Sprintf("回复 #%d", list[i].TargetID)
			}
		}
	}
	return list
}

// ResolveReport 在事务内处理内容举报（下架目标或驳回），向举报人发送系统通知并记录审计日志。
func (s *SiteService) ResolveReport(ctx context.Context, operator *model.User, reportID uint64, action, note, ip string) error {
	if action != "delete_target" && action != "reject" {
		return fmt.Errorf("%w: 无效的处理动作", ErrInvalidInput)
	}
	note = strings.TrimSpace(note)
	now := time.Now()

	var reporterID uint64
	var notifyTitle, notifyContent string

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rep model.Report
		if err := tx.First(&rep, reportID).Error; err != nil {
			return ErrNotFound
		}
		if rep.Status != 0 {
			return fmt.Errorf("%w: 该举报已被处理过", ErrConflict)
		}
		reporterID = rep.ReporterID

		var newStatus int8 = 2
		if action == "delete_target" {
			newStatus = 1
			if rep.TargetType == "thread" {
				var t model.Thread
				if err := tx.Where("id = ? AND deleted_at IS NULL", rep.TargetID).First(&t).Error; err == nil {
					reason := fmt.Sprintf("举报核实下架未结悬赏主题《%s》退还酷币", t.Title)
					if err := softDeleteThreadTx(tx, &t, reason, now); err != nil && !errors.Is(err, ErrNotFound) {
						return err
					}
				}
			} else {
				var r model.Reply
				if err := tx.Where("id = ? AND deleted_at IS NULL", rep.TargetID).First(&r).Error; err == nil {
					if err := softDeleteReplyTx(tx, &r, now); err != nil {
						return err
					}
				}
			}
			notifyTitle = "你提交的内容举报已核实并处理"
			notifyContent = fmt.Sprintf("感谢你协助维护社区环境！举报原因：%s。\n处理结果：版主已下架违规内容。", rep.Reason)
		} else {
			notifyTitle = "你提交的内容举报已审核完成"
			notifyContent = fmt.Sprintf("举报原因：%s。\n处理结果：经版主核查暂未构成违规，已结案。", rep.Reason)
		}
		if note != "" {
			notifyContent += "\n版主备注：" + note
		}

		if err := tx.Model(&model.Report{}).Where("id = ?", rep.ID).Updates(map[string]any{
			"status":      newStatus,
			"handler_id":  operator.ID,
			"handle_note": note,
			"handled_at":  now,
		}).Error; err != nil {
			return err
		}

		return tx.Create(&model.Notification{
			UserID:    rep.ReporterID,
			ActorID:   &operator.ID,
			Type:      "system",
			Title:     notifyTitle,
			Content:   notifyContent,
			Link:      "",
			IsRead:    false,
			CreatedAt: now,
		}).Error
	})
	if err != nil {
		return err
	}

	invalidateUnreadCache(ctx, s.rdb, reporterID)
	if action == "delete_target" {
		invalidateForumMetaCaches(ctx, s.rdb)
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminThreadsManage, "report."+action, "report", &reportID,
			fmt.Sprintf("处理举报 #%d (%s) 备注:%s", reportID, action, note), ip)
	}
	return nil
}
