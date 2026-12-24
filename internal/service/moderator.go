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

// attachBoardModerators 批量加载版块列表关联的版主用户，避免 N+1 查询。
func attachBoardModerators(ctx context.Context, db *gorm.DB, boards []model.Board) {
	if db == nil || len(boards) == 0 {
		return
	}
	boardIDs := make([]uint64, len(boards))
	for i, b := range boards {
		boardIDs[i] = b.ID
	}
	var rels []model.BoardModerator
	if err := db.WithContext(ctx).
		Preload("User", func(tx *gorm.DB) *gorm.DB {
			return tx.Select("id, username, avatar, role_title, status")
		}).
		Where("board_id IN ?", boardIDs).
		Order("created_at ASC, user_id ASC").
		Find(&rels).Error; err != nil {
		return
	}
	modMap := make(map[uint64][]model.User, len(boards))
	for _, r := range rels {
		if r.User.ID == 0 || r.User.IsBanned() {
			continue
		}
		modMap[r.BoardID] = append(modMap[r.BoardID], r.User)
	}
	for i := range boards {
		boards[i].Moderators = modMap[boards[i].ID]
	}
}

// GetBoardModeratorIDs 返回指定版块当前所有版主的用户 ID 集合。
func (s *ForumService) GetBoardModeratorIDs(ctx context.Context, boardID uint64) map[uint64]bool {
	res := make(map[uint64]bool)
	if s.db == nil || boardID == 0 {
		return res
	}
	var ids []uint64
	_ = s.db.WithContext(ctx).Model(&model.BoardModerator{}).
		Where("board_id = ?", boardID).
		Pluck("user_id", &ids).Error
	for _, id := range ids {
		res[id] = true
	}
	return res
}

// ListUserModeratedBoards 返回指定用户担任版主的版块列表（按排序升序）。
func (s *ForumService) ListUserModeratedBoards(ctx context.Context, userID uint64) []model.Board {
	if s.db == nil || userID == 0 {
		return nil
	}
	var boards []model.Board
	_ = s.db.WithContext(ctx).
		Joins("JOIN board_moderators bm ON bm.board_id = boards.id").
		Where("bm.user_id = ? AND boards.is_hidden = 0", userID).
		Order("boards.sort_order ASC, boards.id ASC").
		Find(&boards).Error
	return boards
}

// parseModeratorUsernames 解析逗号/空格分隔的版主用户名列表并去重（单版块最多 8 名版主）。
func parseModeratorUsernames(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == ' ' || r == '\n' || r == '\t'
	})
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		u := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(p), "@"))
		if u == "" {
			continue
		}
		key := strings.ToLower(u)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, u)
		if len(out) >= 8 {
			break
		}
	}
	return out
}

// replaceBoardModeratorsTx 在事务内校验用户名有效性并全量更新指定版块的版主绑定关系。
func replaceBoardModeratorsTx(tx *gorm.DB, boardID uint64, usernames []string, now time.Time) ([]string, error) {
	if err := tx.Where("board_id = ?", boardID).Delete(&model.BoardModerator{}).Error; err != nil {
		return nil, err
	}
	if len(usernames) == 0 {
		return nil, nil
	}

	var users []model.User
	if err := tx.Select("id, username, status").Where("username IN ?", usernames).Find(&users).Error; err != nil {
		return nil, err
	}
	byLower := make(map[string]model.User, len(users))
	for _, u := range users {
		byLower[strings.ToLower(u.Username)] = u
	}

	resolved := make([]string, 0, len(usernames))
	for _, uname := range usernames {
		u, ok := byLower[strings.ToLower(uname)]
		if !ok {
			return nil, fmt.Errorf("%w: 未找到用户「%s」", ErrInvalidInput, uname)
		}
		if u.IsBanned() {
			return nil, fmt.Errorf("%w: 用户「%s」已被封禁，不可设为版主", ErrInvalidInput, u.Username)
		}
		if err := tx.Create(&model.BoardModerator{
			BoardID:   boardID,
			UserID:    u.ID,
			CreatedAt: now,
		}).Error; err != nil {
			return nil, err
		}
		resolved = append(resolved, u.Username)
	}
	return resolved, nil
}

// IsBoardModerator 判断指定用户是否被任命为对应版块的版主。
func (s *ForumService) IsBoardModerator(ctx context.Context, boardID, userID uint64) bool {
	if s.db == nil || boardID == 0 || userID == 0 {
		return false
	}
	var cnt int64
	_ = s.db.WithContext(ctx).Model(&model.BoardModerator{}).
		Where("board_id = ? AND user_id = ?", boardID, userID).
		Count(&cnt).Error
	return cnt > 0
}

// CanModerateBoard 判断用户是否具备指定版块的版务管理权限（超管、全局主题管理权限或分版块版主）。
func (s *ForumService) CanModerateBoard(ctx context.Context, rbac *RBACService, user *model.User, boardID uint64) bool {
	if user == nil || user.IsBanned() || user.IsMuted() {
		return false
	}
	if user.IsAdmin {
		return true
	}
	if rbac != nil && rbac.HasPermission(ctx, user, PermAdminThreadsManage) {
		return true
	}
	return s.IsBoardModerator(ctx, boardID, user.ID)
}

// executeThreadModeration 执行主题置顶、加精、锁定、移动版块或软删除，并写入审计日志与作者通知。
func executeThreadModeration(
	ctx context.Context,
	db *gorm.DB,
	rdb *redis.Client,
	siteSvc *SiteService,
	rbac *RBACService,
	operator *model.User,
	t *model.Thread,
	permCode string,
	action string,
	targetBoardSlug string,
	ip string,
) (string, error) {
	now := time.Now()
	updates := map[string]any{"updated_at": now}
	detail := ""
	threadID := t.ID

	var oldBoard model.Board
	_ = db.WithContext(ctx).Select("id, slug, name").First(&oldBoard, t.BoardID).Error

	switch action {
	case "toggle_pin":
		next := !t.IsPinned
		updates["is_pinned"] = next
		if next {
			updates["bumped_at"] = now
			detail = fmt.Sprintf("置顶主题《%s》", t.Title)
		} else {
			detail = fmt.Sprintf("取消置顶主题《%s》", t.Title)
		}
	case "toggle_digest":
		next := !t.IsDigest
		updates["is_digest"] = next
		if next {
			detail = fmt.Sprintf("设为精华主题《%s》", t.Title)
		} else {
			detail = fmt.Sprintf("取消精华主题《%s》", t.Title)
		}
	case "toggle_lock":
		next := !t.IsLocked
		updates["is_locked"] = next
		if next {
			detail = fmt.Sprintf("锁定主题《%s》禁止回复", t.Title)
		} else {
			detail = fmt.Sprintf("解锁主题《%s》恢复回复", t.Title)
		}
	case "move_board":
		slug := strings.TrimSpace(targetBoardSlug)
		if slug == "" {
			return "", fmt.Errorf("%w: 请选择目标版块", ErrInvalidInput)
		}
		var destBoard model.Board
		if err := db.WithContext(ctx).Where("slug = ? AND is_hidden = 0", slug).First(&destBoard).Error; err != nil {
			return "", fmt.Errorf("%w: 目标版块不存在或不可用", ErrNotFound)
		}
		if destBoard.ID == t.BoardID {
			return destBoard.Slug, nil
		}
		if err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&model.Thread{}).Where("id = ?", threadID).Updates(map[string]any{
				"board_id":   destBoard.ID,
				"updated_at": now,
			}).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.Board{}).Where("id = ? AND topics_count > 0", t.BoardID).
				UpdateColumn("topics_count", gorm.Expr("topics_count - 1")).Error; err != nil {
				return err
			}
			boardUpdate := tx.Model(&model.Board{}).Where("id = ?", destBoard.ID).
				UpdateColumn("topics_count", gorm.Expr("topics_count + 1"))
			if boardUpdate.Error != nil {
				return boardUpdate.Error
			}
			if boardUpdate.RowsAffected == 0 {
				return ErrNotFound
			}
			if t.UserID != operator.ID {
				if err := tx.Create(&model.Notification{
					UserID:    t.UserID,
					ActorID:   &operator.ID,
					Type:      "system",
					Title:     fmt.Sprintf("你的主题《%s》已被移至版块「%s」", t.Title, destBoard.Name),
					Link:      fmt.Sprintf("/t/%d", t.ID),
					IsRead:    false,
					CreatedAt: now,
				}).Error; err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return "", err
		}
		if t.UserID != operator.ID {
			invalidateUnreadCache(ctx, rdb, t.UserID)
		}
		invalidateForumMetaCaches(ctx, rdb)
		detail = fmt.Sprintf("将主题《%s》从「%s」移至「%s」", t.Title, oldBoard.Name, destBoard.Name)
		if rbac != nil {
			rbac.RecordAuditLog(ctx, operator, permCode, "thread.move_board", "thread", &threadID, detail, ip)
		}
		return destBoard.Slug, nil
	case "delete":
		detail = fmt.Sprintf("删除主题《%s》", t.Title)
		if err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			reason := fmt.Sprintf("版务删除未结悬赏主题《%s》退还酷币", t.Title)
			return softDeleteThreadTx(tx, t, reason, now)
		}); err != nil {
			return "", err
		}
		if t.UserID != operator.ID {
			logDBErr("thread.delete.notify", db.WithContext(ctx).Create(&model.Notification{
				UserID:    t.UserID,
				ActorID:   &operator.ID,
				Type:      "system",
				Title:     fmt.Sprintf("你的主题《%s》已被版务下架处理", t.Title),
				Link:      "/b/" + oldBoard.Slug,
				IsRead:    false,
				CreatedAt: now,
			}).Error, "thread_id", t.ID)
			invalidateUnreadCache(ctx, rdb, t.UserID)
		}
		invalidateForumMetaCaches(ctx, rdb)
		if rbac != nil {
			rbac.RecordAuditLog(ctx, operator, permCode, "thread.delete", "thread", &threadID, detail, ip)
		}
		return oldBoard.Slug, nil
	default:
		return "", ErrInvalidInput
	}

	if err := db.WithContext(ctx).Model(&model.Thread{}).Where("id = ?", threadID).Updates(updates).Error; err != nil {
		return "", err
	}
	if action == "toggle_digest" && !t.IsDigest {
		digestRep := DefaultSiteConfig("").DigestRep
		if siteSvc != nil {
			digestRep = siteSvc.GetConfig(ctx).DigestRep
		}
		link := fmt.Sprintf("/t/%d", t.ID)
		var already int64
		if err := db.WithContext(ctx).Model(&model.Notification{}).
			Where("user_id = ? AND type = ? AND link = ? AND title LIKE ?", t.UserID, "system", link, "%设为精华%").
			Count(&already).Error; err != nil {
			logDBErr("thread.digest.check_notified", err, "thread_id", t.ID)
		} else if already == 0 && t.UserID > 0 {
			if err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				if digestRep > 0 {
					if _, err := grantReputationTx(ctx, tx, rdb, t.UserID, digestRep, 0, now); err != nil {
						return err
					}
				}
				return tx.Create(&model.Notification{
					UserID:    t.UserID,
					ActorID:   &operator.ID,
					Type:      "system",
					Title:     fmt.Sprintf("你的主题《%s》已被设为精华！", t.Title),
					Content:   fmt.Sprintf("感谢你的高质量内容分享，系统已自动奖励 +%d 社区威望（不受每日上限限制）。", digestRep),
					Link:      link,
					IsRead:    false,
					CreatedAt: now,
				}).Error
			}); err != nil {
				logDBErr("thread.digest.reward", err, "thread_id", t.ID)
			} else {
				invalidateUnreadCache(ctx, rdb, t.UserID)
			}
		}
	}
	invalidateForumMetaCaches(ctx, rdb)
	if rbac != nil {
		rbac.RecordAuditLog(ctx, operator, permCode, "thread."+action, "thread", &threadID, detail, ip)
	}
	return oldBoard.Slug, nil
}

// ModerateThreadFront 校验版主或全局内容管理员身份后执行帖内快捷版务操作。
func (s *ForumService) ModerateThreadFront(ctx context.Context, rbac *RBACService, operator *model.User, threadID uint64, action, targetBoardSlug, ip string) (string, error) {
	var t model.Thread
	if err := s.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", threadID).First(&t).Error; err != nil {
		return "", ErrNotFound
	}
	if !s.CanModerateBoard(ctx, rbac, operator, t.BoardID) {
		return "", fmt.Errorf("%w: 无当前版块的版务管理权限", ErrForbidden)
	}
	permCode := "board.moderator"
	if operator.IsAdmin || (rbac != nil && rbac.HasPermission(ctx, operator, PermAdminThreadsManage)) {
		permCode = PermAdminThreadsManage
	}
	if action == "move_board" && permCode != PermAdminThreadsManage {
		slug := strings.TrimSpace(targetBoardSlug)
		if slug == "" {
			return "", fmt.Errorf("%w: 请选择要移至的目标版块", ErrInvalidInput)
		}
		var destBoard model.Board
		if err := s.db.WithContext(ctx).Where("slug = ? AND is_hidden = 0", slug).First(&destBoard).Error; err != nil {
			return "", fmt.Errorf("%w: 目标版块不存在或不可用", ErrNotFound)
		}
		if destBoard.ID != t.BoardID && !s.CanModerateBoard(ctx, rbac, operator, destBoard.ID) {
			if allowed, _, detailErr := destBoard.EvaluatePostAccess(operator, false, time.Now()); !allowed {
				return "", fmt.Errorf("%w: 无权将主题移入版块「%s」（%s）", ErrForbidden, destBoard.Name, detailErr)
			}
		}
	}
	return executeThreadModeration(ctx, s.db, s.rdb, s.siteSvc, rbac, operator, &t, permCode, action, targetBoardSlug, ip)
}

// ModerateReplyFront 校验版主或全局内容管理员身份后软删除违规回复楼层并写入审计日志。
func (s *ForumService) ModerateReplyFront(ctx context.Context, rbac *RBACService, operator *model.User, replyID uint64, ip string) error {
	var r model.Reply
	if err := s.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", replyID).First(&r).Error; err != nil {
		return ErrNotFound
	}
	var t model.Thread
	if err := s.db.WithContext(ctx).Select("id, board_id, title").Where("id = ?", r.ThreadID).First(&t).Error; err != nil {
		return ErrNotFound
	}
	if !s.CanModerateBoard(ctx, rbac, operator, t.BoardID) {
		return fmt.Errorf("%w: 无当前版块的版务管理权限", ErrForbidden)
	}
	now := time.Now()
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return softDeleteReplyTx(tx, &r, now)
	}); err != nil {
		return err
	}
	if r.UserID != operator.ID {
		logDBErr("reply.delete.notify", s.db.WithContext(ctx).Create(&model.Notification{
			UserID:    r.UserID,
			ActorID:   &operator.ID,
			Type:      "system",
			Title:     fmt.Sprintf("你在主题《%s》的 #%d 楼回复已被版务移除", t.Title, r.FloorNum),
			Link:      fmt.Sprintf("/t/%d", t.ID),
			IsRead:    false,
			CreatedAt: now,
		}).Error, "reply_id", r.ID)
		invalidateUnreadCache(ctx, s.rdb, r.UserID)
	}
	invalidateForumMetaCaches(ctx, s.rdb)
	if rbac != nil {
		permCode := "board.moderator"
		if operator.IsAdmin || rbac.HasPermission(ctx, operator, PermAdminThreadsManage) {
			permCode = PermAdminThreadsManage
		}
		rbac.RecordAuditLog(ctx, operator, permCode, "reply.delete", "reply", &replyID,
			fmt.Sprintf("版务移除主题《%s》#%d 楼回复", t.Title, r.FloorNum), ip)
	}
	return nil
}

// AttachBoardAccess 批量评估访问者在给定版块列表上的发帖与回帖权限状态（复用已加载的版主名单，零额外 N+1 查询）。
func (s *ForumService) AttachBoardAccess(ctx context.Context, boards []model.Board, viewer *model.User) {
	if len(boards) == 0 {
		return
	}
	globalStaff := viewer != nil && (viewer.IsAdmin || (s.rbacSvc != nil && s.rbacSvc.HasPermission(ctx, viewer, PermAdminThreadsManage)))
	now := time.Now()
	for i := range boards {
		isStaff := globalStaff || (viewer != nil && boards[i].HasModerator(viewer.ID))
		canPost, shortReason, _ := boards[i].EvaluatePostAccess(viewer, isStaff, now)
		canReply, replyReason := boards[i].EvaluateReplyAccess(viewer, isStaff)
		boards[i].CanViewerPost = canPost
		boards[i].PostBlockReason = shortReason
		boards[i].CanViewerReply = canReply
		boards[i].ReplyBlockReason = replyReason
	}
}

// PopulateBoardAccess 填充单个版块针对当前访问者的发帖与回帖权限状态。
func (s *ForumService) PopulateBoardAccess(ctx context.Context, b *model.Board, viewer *model.User) {
	if b == nil {
		return
	}
	tmp := []model.Board{*b}
	s.AttachBoardAccess(ctx, tmp, viewer)
	b.CanViewerPost = tmp[0].CanViewerPost
	b.PostBlockReason = tmp[0].PostBlockReason
	b.CanViewerReply = tmp[0].CanViewerReply
	b.ReplyBlockReason = tmp[0].ReplyBlockReason
}

func (s *ForumService) checkUserCanPostBoard(ctx context.Context, userID uint64, board *model.Board) error {
	var u model.User
	if err := s.db.WithContext(ctx).Select("id, username, is_admin, reputation, status, created_at").First(&u, userID).Error; err != nil {
		return ErrForbidden
	}
	isStaff := s.CanModerateBoard(ctx, s.rbacSvc, &u, board.ID)
	ok, _, detailErr := board.EvaluatePostAccess(&u, isStaff, time.Now())
	if !ok {
		return fmt.Errorf("%w: %s", ErrForbidden, detailErr)
	}
	return nil
}

func (s *ForumService) checkUserCanReplyBoard(ctx context.Context, userID uint64, board *model.Board) error {
	var u model.User
	if err := s.db.WithContext(ctx).Select("id, username, is_admin, status").First(&u, userID).Error; err != nil {
		return ErrForbidden
	}
	isStaff := s.CanModerateBoard(ctx, s.rbacSvc, &u, board.ID)
	ok, detailErr := board.EvaluateReplyAccess(&u, isStaff)
	if !ok {
		return fmt.Errorf("%w: %s", ErrForbidden, detailErr)
	}
	return nil
}
