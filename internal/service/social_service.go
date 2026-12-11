package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"kubbsv2/internal/model"
)

type SocialService struct {
	db      *gorm.DB
	rdb     *redis.Client
	siteSvc *SiteService
}

type ConversationSummary struct {
	Peer        model.User
	LastContent string
	LastTime    time.Time
	UnreadCount int64
}

type NotificationView struct {
	ID          uint64
	IsBroadcast bool
	Type        string
	Title       string
	Content     string
	Link        string
	HasLink     bool
	IsRead      bool
	CreatedAt   time.Time
}

// hasMeaningfulLink 判断通知跳转链接是否为有效的站内相对路径。
func hasMeaningfulLink(link string) bool {
	link = strings.TrimSpace(link)
	return link != "" && link != "/" && strings.HasPrefix(link, "/") && !strings.HasPrefix(link, "//")
}

// NewSocialService 创建站内通知、私信与广告位服务实例。
func NewSocialService(db *gorm.DB, rdb *redis.Client, siteSvc *SiteService) *SocialService {
	return &SocialService{db: db, rdb: rdb, siteSvc: siteSvc}
}

// makeConvKey 按两个用户 ID 升序拼接生成唯一的私信会话键。
func makeConvKey(a, b uint64) string {
	if a < b {
		return fmt.Sprintf("%d:%d", a, b)
	}
	return fmt.Sprintf("%d:%d", b, a)
}

// annVersion 从 Redis 获取全站公告版本号，用于统一失效未读计数缓存。
func (s *SocialService) annVersion(ctx context.Context) int64 {
	v, err := s.rdb.Get(ctx, "kubbs:ann:ver").Int64()
	if err != nil {
		return 0
	}
	return v
}

// unreadCacheKey 生成携带公告版本号的用户未读消息数 Redis 缓存键。
func (s *SocialService) unreadCacheKey(ctx context.Context, userID uint64) string {
	return fmt.Sprintf("kubbs:unread:%d:v%d", userID, s.annVersion(ctx))
}

// InvalidateUserUnread 清除指定用户的未读消息总数缓存。
func (s *SocialService) InvalidateUserUnread(ctx context.Context, userID uint64) {
	_ = s.rdb.Del(ctx, s.unreadCacheKey(ctx, userID), fmt.Sprintf("kubbs:unread:%d", userID)).Err()
}

// UnreadCount 统计用户未读通知、未读私信与未读系统公告总数，优先读取 Redis 缓存。
func (s *SocialService) UnreadCount(ctx context.Context, userID uint64) int64 {
	if userID == 0 {
		return 0
	}
	key := s.unreadCacheKey(ctx, userID)
	if val, err := s.rdb.Get(ctx, key).Int64(); err == nil {
		return val
	}
	var notifyCount, dmCount, annCount int64
	_ = s.db.WithContext(ctx).Model(&model.Notification{}).
		Where("user_id = ? AND is_read = 0", userID).Count(&notifyCount).Error
	_ = s.db.WithContext(ctx).Model(&model.DirectMessage{}).
		Where("receiver_id = ? AND is_read = 0", userID).Count(&dmCount).Error

	var userCreated time.Time
	_ = s.db.WithContext(ctx).Model(&model.User{}).Select("created_at").Where("id = ?", userID).Scan(&userCreated).Error
	_ = s.db.WithContext(ctx).Raw(`
		SELECT COUNT(*) FROM system_announcements a
		WHERE a.is_active = 1 AND a.created_at >= ?
		  AND NOT EXISTS (
		    SELECT 1 FROM announcement_reads r WHERE r.user_id = ? AND r.announcement_id = a.id
		  )
	`, userCreated, userID).Scan(&annCount).Error

	total := notifyCount + dmCount + annCount
	_ = s.rdb.Set(ctx, key, total, UnreadCountCacheTTL).Err()
	return total
}

// UnreadDMCount 统计指定用户的未读私信条数。
func (s *SocialService) UnreadDMCount(ctx context.Context, userID uint64) int64 {
	if userID == 0 {
		return 0
	}
	var count int64
	_ = s.db.WithContext(ctx).Model(&model.DirectMessage{}).
		Where("receiver_id = ? AND is_read = 0", userID).Count(&count).Error
	return count
}

// ListNotifications 按分类查询用户的个人通知，并在全部/系统分类下合并全站广播公告按时间倒序返回。
func (s *SocialService) ListNotifications(ctx context.Context, userID uint64, filter string) []NotificationView {
	q := s.db.WithContext(ctx).Where("user_id = ?", userID)
	switch filter {
	case "reply":
		q = q.Where("type IN ?", []string{"reply", "quote", "mention"})
	case "system":
		q = q.Where("type IN ?", []string{"like", "tip", "system"})
	}
	var personal []model.Notification
	_ = q.Order("id DESC").Limit(50).Find(&personal).Error

	out := make([]NotificationView, 0, len(personal)+10)
	for _, n := range personal {
		hasLink := hasMeaningfulLink(n.Link)
		actionLink := ""
		if hasLink {
			actionLink = fmt.Sprintf("/notifications/%d/go", n.ID)
		}
		out = append(out, NotificationView{
			ID:        n.ID,
			Type:      n.Type,
			Title:     strings.TrimPrefix(n.Title, "[系统消息] "),
			Content:   n.Content,
			Link:      actionLink,
			HasLink:   hasLink,
			IsRead:    n.IsRead,
			CreatedAt: n.CreatedAt,
		})
	}

	// Merge global broadcast system announcements for "all" and "system" tabs
	if filter == "all" || filter == "system" {
		var userCreated time.Time
		_ = s.db.WithContext(ctx).Model(&model.User{}).Select("created_at").Where("id = ?", userID).Scan(&userCreated).Error

		var anns []model.SystemAnnouncement
		_ = s.db.WithContext(ctx).Where("is_active = 1 AND created_at >= ?", userCreated).
			Order("id DESC").Limit(30).Find(&anns).Error

		if len(anns) > 0 {
			annIDs := make([]uint64, len(anns))
			for i, a := range anns {
				annIDs[i] = a.ID
			}
			var reads []model.AnnouncementRead
			_ = s.db.WithContext(ctx).Where("user_id = ? AND announcement_id IN ?", userID, annIDs).Find(&reads).Error
			readMap := make(map[uint64]bool, len(reads))
			for _, r := range reads {
				readMap[r.AnnouncementID] = true
			}
			for _, a := range anns {
				hasLink := hasMeaningfulLink(a.Link)
				actionLink := ""
				if hasLink {
					actionLink = fmt.Sprintf("/notifications/announcement/%d/go", a.ID)
				}
				out = append(out, NotificationView{
					ID:          a.ID,
					IsBroadcast: true,
					Type:        "system",
					Title:       a.Title,
					Content:     a.Content,
					Link:        actionLink,
					HasLink:     hasLink,
					IsRead:      readMap[a.ID],
					CreatedAt:   a.CreatedAt,
				})
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

// MarkOneReadAndGetLink 将单条个人通知标记为已读、失效未读缓存并返回安全跳转路径。
func (s *SocialService) MarkOneReadAndGetLink(ctx context.Context, userID, notifyID uint64) string {
	var n model.Notification
	if err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", notifyID, userID).First(&n).Error; err != nil {
		return "/notifications"
	}
	if !n.IsRead {
		if err := s.db.WithContext(ctx).Model(&model.Notification{}).Where("id = ?", n.ID).Update("is_read", true).Error; err == nil {
			s.InvalidateUserUnread(ctx, userID)
		}
	}
	if hasMeaningfulLink(n.Link) {
		return n.Link
	}
	return "/notifications"
}

// MarkAnnouncementReadAndGetLink 记录用户已读指定系统公告、失效未读缓存并返回其跳转路径。
func (s *SocialService) MarkAnnouncementReadAndGetLink(ctx context.Context, userID, annID uint64) string {
	var a model.SystemAnnouncement
	if err := s.db.WithContext(ctx).Where("id = ? AND is_active = 1", annID).First(&a).Error; err != nil {
		return "/notifications"
	}
	_ = s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&model.AnnouncementRead{
		UserID:         userID,
		AnnouncementID: annID,
		ReadAt:         time.Now(),
	}).Error
	s.InvalidateUserUnread(ctx, userID)
	if hasMeaningfulLink(a.Link) {
		return a.Link
	}
	return "/notifications"
}

// MarkOneRead 将单条个人通知或广播公告标记为已读，并返回用户最新的未读总数。
func (s *SocialService) MarkOneRead(ctx context.Context, userID, id uint64, isBroadcast bool) int64 {
	if isBroadcast {
		var a model.SystemAnnouncement
		if err := s.db.WithContext(ctx).Where("id = ? AND is_active = 1", id).First(&a).Error; err == nil {
			_ = s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&model.AnnouncementRead{
				UserID:         userID,
				AnnouncementID: id,
				ReadAt:         time.Now(),
			}).Error
			s.InvalidateUserUnread(ctx, userID)
		}
	} else {
		res := s.db.WithContext(ctx).Model(&model.Notification{}).
			Where("id = ? AND user_id = ? AND is_read = 0", id, userID).
			Update("is_read", true)
		if res.Error == nil && res.RowsAffected > 0 {
			s.InvalidateUserUnread(ctx, userID)
		}
	}
	return s.UnreadCount(ctx, userID)
}

// MarkAllRead 将用户的全部个人通知与有效系统公告标记为已读并失效未读缓存。
func (s *SocialService) MarkAllRead(ctx context.Context, userID uint64) error {
	now := time.Now()
	err := s.db.WithContext(ctx).Model(&model.Notification{}).
		Where("user_id = ? AND is_read = 0", userID).
		Update("is_read", true).Error

	var anns []model.SystemAnnouncement
	_ = s.db.WithContext(ctx).Where("is_active = 1").Select("id").Find(&anns).Error
	for _, a := range anns {
		_ = s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&model.AnnouncementRead{
			UserID:         userID,
			AnnouncementID: a.ID,
			ReadAt:         now,
		}).Error
	}

	if err == nil {
		s.InvalidateUserUnread(ctx, userID)
	}
	return err
}

// MarkConversationRead 将指定会话中截至已加载位置的私信标记为已读。
func (s *SocialService) MarkConversationRead(ctx context.Context, userID, peerID, throughID uint64) {
	res := s.db.WithContext(ctx).Model(&model.DirectMessage{}).
		Where("receiver_id = ? AND sender_id = ? AND is_read = 0 AND id <= ?", userID, peerID, throughID).
		Update("is_read", true)
	if res.Error == nil && res.RowsAffected > 0 {
		s.InvalidateUserUnread(ctx, userID)
	}
}

// ListConversations 汇总用户最近的私信会话列表，包含对端用户信息、最新消息与未读条数。
func (s *SocialService) ListConversations(ctx context.Context, userID uint64) []ConversationSummary {
	var msgs []model.DirectMessage
	_ = s.db.WithContext(ctx).Preload("Sender").Preload("Receiver").
		Where("sender_id = ? OR receiver_id = ?", userID, userID).
		Order("id DESC").Limit(100).Find(&msgs).Error

	type unreadRow struct {
		SenderID uint64
		Cnt      int64
	}
	var unreadRows []unreadRow
	_ = s.db.WithContext(ctx).Model(&model.DirectMessage{}).
		Select("sender_id, COUNT(*) AS cnt").
		Where("receiver_id = ? AND is_read = 0", userID).
		Group("sender_id").Scan(&unreadRows).Error
	unreadMap := make(map[uint64]int64, len(unreadRows))
	for _, r := range unreadRows {
		unreadMap[r.SenderID] = r.Cnt
	}

	seen := make(map[string]bool)
	result := make([]ConversationSummary, 0)
	for _, m := range msgs {
		if seen[m.ConvKey] {
			continue
		}
		seen[m.ConvKey] = true
		peer := m.Receiver
		if m.SenderID != userID {
			peer = m.Sender
		}
		result = append(result, ConversationSummary{
			Peer:        peer,
			LastContent: m.Content,
			LastTime:    m.CreatedAt,
			UnreadCount: unreadMap[peer.ID],
		})
	}
	return result
}

// ListMessagesWithPeer 查询最近 100 条私信，按发送顺序返回。
func (s *SocialService) ListMessagesWithPeer(ctx context.Context, userID, peerID uint64) []model.DirectMessage {
	convKey := makeConvKey(userID, peerID)
	var msgs []model.DirectMessage
	if err := s.db.WithContext(ctx).Preload("Sender").
		Where("conv_key = ?", convKey).
		Order("id DESC").Limit(100).Find(&msgs).Error; err != nil {
		return nil
	}
	slices.Reverse(msgs)
	return msgs
}

// SendMessage 校验发送者发言状态、内容敏感词与目标用户后发送私信，并失效接收方的未读缓存。
func (s *SocialService) SendMessage(ctx context.Context, senderID uint64, peerUsername, content string) (*model.DirectMessage, error) {
	if err := ensureUserCanSpeak(ctx, s.db, senderID); err != nil {
		return nil, err
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, fmt.Errorf("%w: 私信内容不能为空", ErrInvalidInput)
	}
	if s.siteSvc != nil {
		filtered, err := s.siteSvc.FilterSensitive(ctx, content)
		if err != nil {
			return nil, err
		}
		content = filtered
	}
	var peer model.User
	if err := s.db.WithContext(ctx).Where("username = ?", peerUsername).First(&peer).Error; err != nil {
		return nil, ErrNotFound
	}
	if peer.ID == senderID {
		return nil, fmt.Errorf("%w: 不能给自己发私信", ErrInvalidInput)
	}

	msg := model.DirectMessage{
		ConvKey:    makeConvKey(senderID, peer.ID),
		SenderID:   senderID,
		ReceiverID: peer.ID,
		Content:    content,
		IsRead:     false,
		CreatedAt:  time.Now(),
	}
	if err := s.db.WithContext(ctx).Create(&msg).Error; err != nil {
		return nil, err
	}
	s.InvalidateUserUnread(ctx, peer.ID)
	return &msg, nil
}

// GetActiveAds 查询当前处于启用状态且在投放有效期内的广告位映射，优先命中 Redis 缓存并在内存中精准校验时间窗。
func (s *SocialService) GetActiveAds(ctx context.Context) map[string]*model.AdSlot {
	var ads []model.AdSlot
	loadedFromCache := false
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, activeAdsCacheKey).Bytes(); err == nil {
			if json.Unmarshal(raw, &ads) == nil {
				loadedFromCache = true
			}
		}
	}
	if !loadedFromCache && s.db != nil {
		_ = s.db.WithContext(ctx).Where("is_active = 1").Order("id ASC").Find(&ads).Error
		if s.rdb != nil {
			if data, err := json.Marshal(ads); err == nil {
				_ = s.rdb.Set(ctx, activeAdsCacheKey, data, ActiveAdsCacheTTL).Err()
			}
		}
	}

	now := time.Now()
	res := make(map[string]*model.AdSlot, len(ads))
	for i := range ads {
		ad := ads[i]
		if ad.StartAt != nil && ad.StartAt.After(now) {
			continue
		}
		if ad.EndAt != nil && ad.EndAt.Before(now) {
			continue
		}
		res[ad.SlotKey] = &ad
	}
	return res
}
