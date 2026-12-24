package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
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
	return link != "" && link != "/" && IsSafeLocalPath(link)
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

// ListNotifications 合并个人通知与全站广播后统一分页，同一秒内按来源和 ID 稳定排序。
func (s *SocialService) ListNotifications(ctx context.Context, userID uint64, filter string, page, size int) ([]NotificationView, bool, error) {
	query := `SELECT id,0 AS is_broadcast,type,title,content,link,is_read,created_at
 FROM notifications WHERE user_id=?`
	args := []any{userID}
	switch filter {
	case "reply":
		query += " AND type IN ('reply','quote','mention')"
	case "system":
		query += " AND type IN ('like','tip','system')"
	}
	if filter == "all" || filter == "system" {
		query += ` UNION ALL
 SELECT a.id,1,'system',a.title,a.content,a.link,r.user_id IS NOT NULL,a.created_at
 FROM system_announcements a
 LEFT JOIN announcement_reads r ON r.announcement_id=a.id AND r.user_id=?
 WHERE a.is_active=1 AND a.created_at >= (SELECT created_at FROM users WHERE id=?)`
		args = append(args, userID, userID)
	}
	query += " ORDER BY created_at DESC,is_broadcast DESC,id DESC LIMIT ? OFFSET ?"
	args = append(args, size+1, (page-1)*size)
	var out []NotificationView
	if err := s.db.WithContext(ctx).Raw(query, args...).Scan(&out).Error; err != nil {
		return nil, false, err
	}
	more := len(out) > size
	if more {
		out = out[:size]
	}
	for i := range out {
		n := &out[i]
		if !n.IsBroadcast {
			n.Title = strings.TrimPrefix(n.Title, "[系统消息] ")
		}
		n.HasLink = hasMeaningfulLink(n.Link)
		n.Link = ""
		if n.HasLink {
			if n.IsBroadcast {
				n.Link = fmt.Sprintf("/notifications/announcement/%d/go", n.ID)
			} else {
				n.Link = fmt.Sprintf("/notifications/%d/go", n.ID)
			}
		}
	}
	return out, more, nil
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
	logDBErr("social.mark_ann_read", s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&model.AnnouncementRead{
		UserID:         userID,
		AnnouncementID: annID,
		ReadAt:         time.Now(),
	}).Error, "user_id", userID, "ann_id", annID)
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
			logDBErr("social.mark_one_read_ann", s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&model.AnnouncementRead{
				UserID:         userID,
				AnnouncementID: id,
				ReadAt:         time.Now(),
			}).Error, "user_id", userID, "ann_id", id)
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
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Notification{}).Where("user_id = ? AND is_read = 0", userID).Update("is_read", true).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO announcement_reads (user_id,announcement_id,read_at)
 SELECT ?,a.id,? FROM system_announcements a
 WHERE a.is_active=1 AND a.created_at >= (SELECT created_at FROM users WHERE id=?)
 AND NOT EXISTS (SELECT 1 FROM announcement_reads r WHERE r.user_id=? AND r.announcement_id=a.id)
 ON DUPLICATE KEY UPDATE read_at=announcement_reads.read_at`, userID, time.Now(), userID, userID).Error
	})
	if err == nil {
		s.InvalidateUserUnread(ctx, userID)
	}
	return err
}

// MarkConversationRead 仅标记当前页展示的私信，保留其他页和新到消息的未读状态。
func (s *SocialService) MarkConversationRead(ctx context.Context, userID, peerID uint64, messages []model.DirectMessage) error {
	ids := make([]uint64, 0, len(messages))
	for _, m := range messages {
		if m.ReceiverID == userID && !m.IsRead {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	res := s.db.WithContext(ctx).Model(&model.DirectMessage{}).Where("receiver_id=? AND sender_id=? AND is_read=0 AND id IN ?", userID, peerID, ids).Update("is_read", true)
	if res.Error == nil {
		s.InvalidateUserUnread(ctx, userID)
	}
	return res.Error
}

// ListConversations 先取每个会话的最新消息，再按会话分页。
func (s *SocialService) ListConversations(ctx context.Context, userID uint64, page int) ([]ConversationSummary, bool, error) {
	const size = 30
	db := s.db.WithContext(ctx)
	latest := db.Model(&model.DirectMessage{}).Select("MAX(id) AS last_id").
		Where("sender_id=? OR receiver_id=?", userID, userID).Group("conv_key").
		Order("last_id DESC").Offset((page - 1) * size).Limit(size + 1)
	var msgs []model.DirectMessage
	if err := db.Preload("Sender").Preload("Receiver").
		Joins("JOIN (?) latest ON latest.last_id=direct_messages.id", latest).
		Order("direct_messages.id DESC").Find(&msgs).Error; err != nil {
		return nil, false, err
	}
	more := len(msgs) > size
	if more {
		msgs = msgs[:size]
	}
	result := make([]ConversationSummary, 0, len(msgs))
	for _, m := range msgs {
		peer := m.Receiver
		if m.SenderID != userID {
			peer = m.Sender
		}
		result = append(result, ConversationSummary{Peer: peer, LastContent: m.Content, LastTime: m.CreatedAt})
	}
	return result, more, nil
}

// FillConversationUnread 在当前页私信标记后更新侧栏数量。
func (s *SocialService) FillConversationUnread(ctx context.Context, userID uint64, convs []ConversationSummary) error {
	if len(convs) == 0 {
		return nil
	}
	peers := make([]uint64, len(convs))
	for i, c := range convs {
		peers[i] = c.Peer.ID
	}
	var rows []struct {
		SenderID uint64
		Cnt      int64
	}
	if err := s.db.WithContext(ctx).Model(&model.DirectMessage{}).
		Select("sender_id,COUNT(*) AS cnt").Where("receiver_id=? AND is_read=0 AND sender_id IN ?", userID, peers).
		Group("sender_id").Scan(&rows).Error; err != nil {
		return err
	}
	counts := make(map[uint64]int64, len(rows))
	for _, r := range rows {
		counts[r.SenderID] = r.Cnt
	}
	for i := range convs {
		convs[i].UnreadCount = counts[convs[i].Peer.ID]
	}
	return nil
}

// ListMessagesWithPeer 从最新消息开始分页，页内按发送时间正序展示。
func (s *SocialService) ListMessagesWithPeer(ctx context.Context, userID, peerID uint64, page int) ([]model.DirectMessage, bool, error) {
	const size = 100
	var msgs []model.DirectMessage
	if err := s.db.WithContext(ctx).Preload("Sender").Where("conv_key=?", makeConvKey(userID, peerID)).
		Order("id DESC").Offset((page - 1) * size).Limit(size + 1).Find(&msgs).Error; err != nil {
		return nil, false, err
	}
	more := len(msgs) > size
	if more {
		msgs = msgs[:size]
	}
	slices.Reverse(msgs)
	return msgs, more, nil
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
	filtered, err := s.siteSvc.FilterSensitive(ctx, content)
	if err != nil {
		return nil, err
	}
	content = filtered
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
