package model

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	UserStatusNormal int8 = 1
	UserStatusMuted  int8 = 2
	UserStatusBanned int8 = 3
)

type User struct {
	ID                  uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Username            string     `gorm:"size:32;uniqueIndex;not null" json:"username"`
	Email               string     `gorm:"size:128;uniqueIndex;not null" json:"email"`
	PasswordHash        string     `gorm:"size:255;not null" json:"-"`
	Avatar              string     `gorm:"size:128;not null" json:"avatar"`
	Cover               string     `gorm:"size:255;not null" json:"cover"`
	CoverPosY           int        `gorm:"not null;default:50" json:"cover_pos_y"`
	RoleTitle           string     `gorm:"size:32;not null" json:"role_title"`
	IsAdmin             bool       `gorm:"not null" json:"is_admin"`
	Bio                 string     `gorm:"size:255;not null" json:"bio"`
	Signature           string     `gorm:"size:255;not null" json:"signature"`
	Coins               uint       `gorm:"not null" json:"coins"`
	Reputation          uint       `gorm:"not null" json:"reputation"`
	EquippedAchievement string     `gorm:"size:32;not null" json:"equipped_achievement"`
	PinnedThreadID      *uint64    `json:"pinned_thread_id"`
	Status              int8       `gorm:"not null" json:"status"`
	LastLoginAt         *time.Time `json:"last_login_at"`
	CreatedAt           time.Time  `gorm:"autoCreateTime:false;not null" json:"created_at"`
	UpdatedAt           time.Time  `gorm:"autoUpdateTime:false;not null" json:"updated_at"`
}

// IsMuted 判断用户当前是否处于禁言状态。
func (u User) IsMuted() bool {
	return u.Status == UserStatusMuted
}

// IsBanned 判断用户当前是否处于封禁状态。
func (u User) IsBanned() bool {
	return u.Status == UserStatusBanned
}

// AvatarURL 返回用户头像地址，未自定义时按用户 ID 分配默认头像。
func (u User) AvatarURL() string {
	if u.Avatar != "" {
		return u.Avatar
	}
	idx := (u.ID % uint64(len(DefaultAvatars))) + 1
	return fmt.Sprintf("/static/avatars/avatar-%d.svg", idx)
}

// CoverURL 返回用户主页封面图地址，未自定义时按用户 ID 分配默认封面。
func (u User) CoverURL() string {
	if u.Cover != "" {
		return u.Cover
	}
	idx := u.ID % uint64(len(DefaultCovers))
	return DefaultCovers[idx].Path
}

// SafeCoverPosY 返回限制在 0 到 100 范围内的封面垂直定位百分比。
func (u User) SafeCoverPosY() int {
	if u.CoverPosY < 0 {
		return 0
	}
	if u.CoverPosY > 100 {
		return 100
	}
	return u.CoverPosY
}

// IsPinnedThread 判断指定主题 ID 是否为用户个人主页置顶的主题。
func (u User) IsPinnedThread(threadID uint64) bool {
	return u.PinnedThreadID != nil && *u.PinnedThreadID == threadID
}

type Board struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Slug         string    `gorm:"size:64;uniqueIndex;not null" json:"slug"`
	GroupName    string    `gorm:"size:64;not null" json:"group_name"`
	Category     string    `gorm:"size:32;not null" json:"category"`
	Name         string    `gorm:"size:64;not null" json:"name"`
	Description  string    `gorm:"size:255;not null" json:"description"`
	Notice       string    `gorm:"size:500;not null" json:"notice"`
	Icon         string    `gorm:"size:64;not null" json:"icon"`
	Tone         string    `gorm:"size:32;not null" json:"tone"`
	SortOrder    int       `gorm:"not null" json:"sort_order"`
	TopicsCount  uint      `gorm:"not null" json:"topics_count"`
	IsHidden     bool      `gorm:"not null" json:"is_hidden"`
	PostPerm     string    `gorm:"column:post_perm;size:16;not null;default:'all'" json:"post_perm"`
	MinPostLevel int       `gorm:"column:min_post_level;not null;default:1" json:"min_post_level"`
	MinPostDays  int       `gorm:"column:min_post_days;not null;default:0" json:"min_post_days"`
	AllowReply   bool      `gorm:"column:allow_reply;not null;default:true" json:"allow_reply"`
	CreatedAt    time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
	UpdatedAt    time.Time `gorm:"autoUpdateTime:false;not null" json:"updated_at"`

	TodayCount       int64  `gorm:"-" json:"today_count"`
	Followed         bool   `gorm:"-" json:"followed"`
	LatestPost       string `gorm:"-" json:"latest_post"`
	Moderators       []User `gorm:"-" json:"moderators,omitempty"`
	CanViewerPost    bool   `gorm:"-" json:"can_viewer_post"`
	PostBlockReason  string `gorm:"-" json:"post_block_reason,omitempty"`
	CanViewerReply   bool   `gorm:"-" json:"can_viewer_reply"`
	ReplyBlockReason string `gorm:"-" json:"reply_block_reason,omitempty"`
}

// NormalizeBoardPostPerm 规范化版块发帖范围枚举，非法或空值回退为 all。
func NormalizeBoardPostPerm(v string) string {
	switch strings.TrimSpace(v) {
	case BoardPostPermStaffOnly, BoardPostPermClosed, BoardPostPermAll:
		return strings.TrimSpace(v)
	default:
		return BoardPostPermAll
	}
}

// NormalizeBoardMinLevel 规范化发帖最低等级门槛至 [1, 8] 范围。
func NormalizeBoardMinLevel(lv int) int {
	if lv < MinBoardPostLevel {
		return MinBoardPostLevel
	}
	if lv > MaxBoardPostLevel {
		return MaxBoardPostLevel
	}
	return lv
}

// NormalizeBoardMinDays 规范化发帖最低注册天数至 [0, 365] 范围。
func NormalizeBoardMinDays(days int) int {
	if days < 0 {
		return 0
	}
	if days > MaxBoardPostDays {
		return MaxBoardPostDays
	}
	return days
}

// EffectivePostPerm 返回生效的发帖身份范围。
func (b Board) EffectivePostPerm() string {
	return NormalizeBoardPostPerm(b.PostPerm)
}

// EffectiveMinPostLevel 返回生效的发帖最低等级门槛。
func (b Board) EffectiveMinPostLevel() int {
	return NormalizeBoardMinLevel(b.MinPostLevel)
}

// EffectiveMinPostDays 返回生效的发帖最低注册天数门槛。
func (b Board) EffectiveMinPostDays() int {
	return NormalizeBoardMinDays(b.MinPostDays)
}

// HasPostRestriction 判断该版块是否配置了非默认的发帖或回帖限制。
func (b Board) HasPostRestriction() bool {
	return b.EffectivePostPerm() != BoardPostPermAll ||
		b.EffectiveMinPostLevel() > MinBoardPostLevel ||
		b.EffectiveMinPostDays() > 0 ||
		!b.AllowReply
}

// PostRuleSummary 返回精简的版块发帖准入规则文案，用于前后台徽章展示。
func (b Board) PostRuleSummary() string {
	switch b.EffectivePostPerm() {
	case BoardPostPermClosed:
		return "归档停发"
	case BoardPostPermStaffOnly:
		return "仅版务可发帖"
	default:
		lv := b.EffectiveMinPostLevel()
		days := b.EffectiveMinPostDays()
		if lv > 1 && days > 0 {
			return fmt.Sprintf("LV.%d+ · 注册满%d天", lv, days)
		}
		if lv > 1 {
			return fmt.Sprintf("LV.%d+ 可发帖", lv)
		}
		if days > 0 {
			return fmt.Sprintf("注册满%d天可发帖", days)
		}
		return "全员可发"
	}
}

// HasModerator 判断给定用户 ID 是否在已预加载的本版块版主名单中。
func (b Board) HasModerator(userID uint64) bool {
	if userID == 0 {
		return false
	}
	for _, m := range b.Moderators {
		if m.ID == userID {
			return true
		}
	}
	return false
}

// EvaluatePostAccess 评估指定用户（含未登录访客 nil）在当前版块的发帖准入结果。
func (b Board) EvaluatePostAccess(user *User, isBoardStaff bool, now time.Time) (allowed bool, shortReason, detailErr string) {
	perm := b.EffectivePostPerm()
	if perm == BoardPostPermClosed {
		return false, "版块已归档停发", fmt.Sprintf("「%s」版块已归档封存，暂不接受发布新主题", b.Name)
	}
	if user == nil {
		if perm == BoardPostPermStaffOnly {
			return false, "仅版务可发帖", fmt.Sprintf("「%s」版块仅限管理员与本版版主发布新主题", b.Name)
		}
		return true, "", ""
	}
	if isBoardStaff {
		return true, "", ""
	}
	if perm == BoardPostPermStaffOnly {
		return false, "仅版务可发帖", fmt.Sprintf("「%s」版块仅限管理员与本版版主发布新主题", b.Name)
	}

	minLv := b.EffectiveMinPostLevel()
	minDays := b.EffectiveMinPostDays()
	userLv := user.Level()
	regDays := int(now.Sub(user.CreatedAt).Hours() / 24)
	if regDays < 0 {
		regDays = 0
	}

	needLv := userLv < minLv
	needDays := regDays < minDays
	switch {
	case needLv && needDays:
		return false,
			fmt.Sprintf("需 LV.%d 且满 %d 天", minLv, minDays),
			fmt.Sprintf("「%s」版块要求达到 LV.%d 且注册满 %d 天方可发帖（当前 LV.%d，已注册 %d 天）", b.Name, minLv, minDays, userLv, regDays)
	case needLv:
		return false,
			fmt.Sprintf("需 LV.%d（当前 LV.%d）", minLv, userLv),
			fmt.Sprintf("「%s」版块要求达到 LV.%d 及以上方可发帖（当前为 LV.%d）", b.Name, minLv, userLv)
	case needDays:
		return false,
			fmt.Sprintf("需注册满 %d 天（已 %d 天）", minDays, regDays),
			fmt.Sprintf("「%s」版块要求注册满 %d 天方可发帖（当前已注册 %d 天）", b.Name, minDays, regDays)
	default:
		return true, "", ""
	}
}

// EvaluateReplyAccess 评估指定用户在当前版块是否允许发表回复。
func (b Board) EvaluateReplyAccess(user *User, isBoardStaff bool) (allowed bool, detailErr string) {
	if b.AllowReply || isBoardStaff {
		return true, ""
	}
	return false, fmt.Sprintf("「%s」版块仅限管理员与本版版主发表回复", b.Name)
}

// ModeratorUsernames 返回以英文逗号拼接的版主用户名字符串，供表单回填使用。
func (b Board) ModeratorUsernames() string {
	if len(b.Moderators) == 0 {
		return ""
	}
	out := ""
	for i, u := range b.Moderators {
		if i > 0 {
			out += ", "
		}
		out += u.Username
	}
	return out
}

type BoardModerator struct {
	BoardID   uint64    `gorm:"primaryKey" json:"board_id"`
	UserID    uint64    `gorm:"primaryKey;index:idx_board_mods_user" json:"user_id"`
	CreatedAt time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`

	User User `gorm:"foreignKey:UserID" json:"user"`
}

type ThreadUnlock struct {
	UserID    uint64    `gorm:"primaryKey" json:"user_id"`
	ThreadID  uint64    `gorm:"primaryKey;index:idx_thread_unlocks_thread" json:"thread_id"`
	AuthorID  uint64    `gorm:"not null" json:"author_id"`
	Coins     uint      `gorm:"not null" json:"coins"`
	CreatedAt time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
}

type BoardFollow struct {
	UserID    uint64    `gorm:"primaryKey"`
	BoardID   uint64    `gorm:"primaryKey"`
	CreatedAt time.Time `gorm:"autoCreateTime:false;not null"`
}

type Thread struct {
	ID              uint64          `gorm:"primaryKey;autoIncrement" json:"id"`
	BoardID         uint64          `gorm:"not null" json:"board_id"`
	UserID          uint64          `gorm:"not null" json:"user_id"`
	Title           string          `gorm:"size:120;not null" json:"title"`
	ContentMD       string          `gorm:"column:content_md;type:mediumtext;not null" json:"content_md"`
	ContentHTML     string          `gorm:"column:content_html;type:mediumtext;not null" json:"content_html"`
	TagsJSON        json.RawMessage `gorm:"column:tags_json;type:json" json:"tags_json"`
	IsPinned        bool            `gorm:"not null" json:"is_pinned"`
	IsDigest        bool            `gorm:"not null" json:"is_digest"`
	IsLocked        bool            `gorm:"not null" json:"is_locked"`
	ViewsCount      uint            `gorm:"not null" json:"views_count"`
	LikesCount      uint            `gorm:"not null" json:"likes_count"`
	RepliesCount    uint            `gorm:"not null" json:"replies_count"`
	AcceptedReplyID *uint64         `json:"accepted_reply_id"`
	BountyCoins     uint            `gorm:"not null" json:"bounty_coins"`
	BountyPaid      bool            `gorm:"not null" json:"bounty_paid"`
	TipsTotal       uint            `gorm:"not null" json:"tips_total"`
	LastReplyUserID *uint64         `json:"last_reply_user_id"`
	LastReplyAt     *time.Time      `json:"last_reply_at"`
	BumpedAt        time.Time       `gorm:"not null" json:"bumped_at"`
	DeletedAt       *time.Time      `json:"deleted_at"`
	CreatedAt       time.Time       `gorm:"autoCreateTime:false;not null" json:"created_at"`
	UpdatedAt       time.Time       `gorm:"autoUpdateTime:false;not null" json:"updated_at"`

	Board         Board    `gorm:"foreignKey:BoardID" json:"board"`
	Author        User     `gorm:"foreignKey:UserID" json:"author"`
	LastReplyUser *User    `gorm:"foreignKey:LastReplyUserID" json:"last_reply_user,omitempty"`
	Tags          []string `gorm:"-" json:"tags"`
	HasPoll       bool     `gorm:"-" json:"has_poll"`
}

// IsAcceptedReply 判断指定回复 ID 是否为当前主题已采纳的最佳答案。
func (t Thread) IsAcceptedReply(replyID uint64) bool {
	return t.AcceptedReplyID != nil && *t.AcceptedReplyID == replyID
}

// ParseTags 解析主题的 JSON 标签字段并缓存到 Tags 切片后返回。
func (t *Thread) ParseTags() []string {
	if len(t.Tags) > 0 {
		return t.Tags
	}
	if len(t.TagsJSON) == 0 {
		return nil
	}
	var tags []string
	if err := json.Unmarshal(t.TagsJSON, &tags); err == nil {
		t.Tags = tags
	}
	return t.Tags
}

type Reply struct {
	ID           uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	ThreadID     uint64     `gorm:"not null" json:"thread_id"`
	UserID       uint64     `gorm:"not null" json:"user_id"`
	FloorNum     uint       `gorm:"not null" json:"floor_num"`
	QuoteReplyID *uint64    `json:"quote_reply_id"`
	ContentMD    string     `gorm:"column:content_md;type:text;not null" json:"content_md"`
	ContentHTML  string     `gorm:"column:content_html;type:text;not null" json:"content_html"`
	LikesCount   uint       `gorm:"not null" json:"likes_count"`
	TipsTotal    uint       `gorm:"not null" json:"tips_total"`
	DeletedAt    *time.Time `json:"deleted_at"`
	CreatedAt    time.Time  `gorm:"autoCreateTime:false;not null" json:"created_at"`
	UpdatedAt    time.Time  `gorm:"autoUpdateTime:false;not null" json:"updated_at"`

	Author     User   `gorm:"foreignKey:UserID" json:"author"`
	QuoteReply *Reply `gorm:"foreignKey:QuoteReplyID" json:"quote_reply,omitempty"`
	Thread     Thread `gorm:"foreignKey:ThreadID" json:"-"`
	Liked      bool   `gorm:"-" json:"liked"`
}

type ThreadLike struct {
	UserID    uint64    `gorm:"primaryKey"`
	ThreadID  uint64    `gorm:"primaryKey"`
	CreatedAt time.Time `gorm:"autoCreateTime:false;not null"`
}

type ReplyLike struct {
	UserID    uint64    `gorm:"primaryKey"`
	ReplyID   uint64    `gorm:"primaryKey"`
	CreatedAt time.Time `gorm:"autoCreateTime:false;not null"`
}

type Bookmark struct {
	UserID    uint64    `gorm:"primaryKey"`
	ThreadID  uint64    `gorm:"primaryKey"`
	CreatedAt time.Time `gorm:"autoCreateTime:false;not null"`
}

type CoinLog struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID       uint64    `gorm:"not null" json:"user_id"`
	Delta        int       `gorm:"not null" json:"delta"`
	BalanceAfter uint      `gorm:"not null" json:"balance_after"`
	BizType      string    `gorm:"size:32;not null" json:"biz_type"`
	BizID        *uint64   `json:"biz_id"`
	Reason       string    `gorm:"size:255;not null" json:"reason"`
	CreatedAt    time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
}

type InviteCode struct {
	ID        uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Code      string     `gorm:"size:32;uniqueIndex;not null" json:"code"`
	CreatorID uint64     `gorm:"not null" json:"creator_id"`
	UsedBy    *uint64    `json:"used_by"`
	UsedAt    *time.Time `json:"used_at"`
	CreatedAt time.Time  `gorm:"autoCreateTime:false;not null" json:"created_at"`
}

type Notification struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID    uint64    `gorm:"not null" json:"user_id"`
	ActorID   *uint64   `json:"actor_id"`
	Type      string    `gorm:"size:24;not null" json:"type"`
	Title     string    `gorm:"size:255;not null" json:"title"`
	Content   string    `gorm:"size:500;not null" json:"content"`
	Link      string    `gorm:"size:255;not null" json:"link"`
	IsRead    bool      `gorm:"not null" json:"is_read"`
	CreatedAt time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
}

type DirectMessage struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	ConvKey    string    `gorm:"size:64;not null" json:"conv_key"`
	SenderID   uint64    `gorm:"not null" json:"sender_id"`
	ReceiverID uint64    `gorm:"not null" json:"receiver_id"`
	Content    string    `gorm:"type:text;not null" json:"content"`
	IsRead     bool      `gorm:"not null" json:"is_read"`
	CreatedAt  time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`

	Sender   User `gorm:"foreignKey:SenderID" json:"sender"`
	Receiver User `gorm:"foreignKey:ReceiverID" json:"receiver"`
}

type AdSlot struct {
	ID          uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	SlotKey     string     `gorm:"size:64;not null" json:"slot_key"`
	Variant     string     `gorm:"size:16;not null" json:"variant"`
	Tag         string     `gorm:"size:32;not null" json:"tag"`
	Badge       string     `gorm:"size:32;not null" json:"badge"`
	Headline    string     `gorm:"size:100;not null" json:"headline"`
	Title       string     `gorm:"size:160;not null" json:"title"`
	Description string     `gorm:"size:255;not null" json:"description"`
	CTAText     string     `gorm:"column:cta_text;size:32;not null" json:"cta_text"`
	TargetURL   string     `gorm:"column:target_url;size:255;not null" json:"target_url"`
	IsActive    bool       `gorm:"not null" json:"is_active"`
	StartAt     *time.Time `json:"start_at"`
	EndAt       *time.Time `json:"end_at"`
	CreatedAt   time.Time  `gorm:"autoCreateTime:false;not null" json:"created_at"`
	UpdatedAt   time.Time  `gorm:"autoUpdateTime:false;not null" json:"updated_at"`
}

type Poll struct {
	ID          uint64       `gorm:"primaryKey;autoIncrement" json:"id"`
	ThreadID    uint64       `gorm:"uniqueIndex;not null" json:"thread_id"`
	Title       string       `gorm:"size:120;not null" json:"title"`
	IsMultiple  bool         `gorm:"not null" json:"is_multiple"`
	TotalVoters uint         `gorm:"not null" json:"total_voters"`
	ExpiresAt   *time.Time   `json:"expires_at"`
	CreatedAt   time.Time    `gorm:"autoCreateTime:false;not null" json:"created_at"`
	Options     []PollOption `gorm:"foreignKey:PollID" json:"options"`

	UserVoted  bool `gorm:"-" json:"user_voted"`
	IsExpired  bool `gorm:"-" json:"is_expired"`
	TotalVotes uint `gorm:"-" json:"total_votes"`
}

type PollOption struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	PollID     uint64    `gorm:"not null" json:"poll_id"`
	Label      string    `gorm:"size:100;not null" json:"label"`
	VotesCount uint      `gorm:"not null" json:"votes_count"`
	SortOrder  int       `gorm:"not null" json:"sort_order"`
	CreatedAt  time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`

	Percent  int  `gorm:"-" json:"percent"`
	Selected bool `gorm:"-" json:"selected"`
}

type PollVote struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	PollID    uint64    `gorm:"not null" json:"poll_id"`
	OptionID  uint64    `gorm:"not null" json:"option_id"`
	UserID    uint64    `gorm:"not null" json:"user_id"`
	CreatedAt time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
}

type Role struct {
	ID          uint64       `gorm:"primaryKey;autoIncrement" json:"id"`
	Code        string       `gorm:"size:32;uniqueIndex;not null" json:"code"`
	Name        string       `gorm:"size:64;not null" json:"name"`
	Description string       `gorm:"size:255;not null" json:"description"`
	CreatedAt   time.Time    `gorm:"autoCreateTime:false;not null" json:"created_at"`
	Permissions []Permission `gorm:"many2many:role_permissions;" json:"permissions,omitempty"`
}

type Permission struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Code        string    `gorm:"size:64;uniqueIndex;not null" json:"code"`
	GroupName   string    `gorm:"size:32;not null" json:"group_name"`
	Name        string    `gorm:"size:64;not null" json:"name"`
	Description string    `gorm:"size:255;not null" json:"description"`
	CreatedAt   time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
}

type RolePermission struct {
	RoleID       uint64    `gorm:"primaryKey"`
	PermissionID uint64    `gorm:"primaryKey"`
	CreatedAt    time.Time `gorm:"autoCreateTime:false;not null"`
}

type UserRole struct {
	UserID    uint64    `gorm:"primaryKey"`
	RoleID    uint64    `gorm:"primaryKey"`
	CreatedAt time.Time `gorm:"autoCreateTime:false;not null"`
}

type AuditLog struct {
	ID             uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	OperatorID     uint64    `gorm:"not null" json:"operator_id"`
	OperatorName   string    `gorm:"size:32;not null" json:"operator_name"`
	PermissionCode string    `gorm:"size:64;not null" json:"permission_code"`
	Action         string    `gorm:"size:64;not null" json:"action"`
	TargetType     string    `gorm:"size:32;not null" json:"target_type"`
	TargetID       *uint64   `json:"target_id"`
	Detail         string    `gorm:"size:500;not null" json:"detail"`
	IP             string    `gorm:"size:64;not null" json:"ip"`
	CreatedAt      time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
}

type ShopItem struct {
	ID          uint64          `gorm:"primaryKey;autoIncrement" json:"id"`
	Code        string          `gorm:"size:32;uniqueIndex;not null" json:"code"`
	Name        string          `gorm:"size:64;not null" json:"name"`
	Icon        string          `gorm:"size:64;not null" json:"icon"`
	Tone        string          `gorm:"size:32;not null" json:"tone"`
	Price       uint            `gorm:"not null" json:"price"`
	Description string          `gorm:"size:255;not null" json:"description"`
	ConfigJSON  json.RawMessage `gorm:"column:config_json;type:json" json:"config_json"`
	SortOrder   int             `gorm:"not null" json:"sort_order"`
	IsActive    bool            `gorm:"not null" json:"is_active"`
	CreatedAt   time.Time       `gorm:"autoCreateTime:false;not null" json:"created_at"`
	UpdatedAt   time.Time       `gorm:"autoUpdateTime:false;not null" json:"updated_at"`
}

// ConfigString 返回商品扩展配置的 JSON 字符串，为空时返回空对象 "{}"。
func (s ShopItem) ConfigString() string {
	if len(s.ConfigJSON) == 0 {
		return "{}"
	}
	return string(s.ConfigJSON)
}

// ConfigInt 从商品扩展配置 JSON 中读取指定键的正整数值，缺失或无效时返回默认值。
func (s ShopItem) ConfigInt(key string, fallback int) int {
	if len(s.ConfigJSON) == 0 {
		return fallback
	}
	var m map[string]any
	if err := json.Unmarshal(s.ConfigJSON, &m); err != nil {
		return fallback
	}
	if v, ok := m[key].(float64); ok && int(v) > 0 {
		return int(v)
	}
	return fallback
}

// ConfigStr 从商品扩展配置 JSON 中读取指定键的非空字符串值，缺失或无效时返回默认值。
func (s ShopItem) ConfigStr(key, fallback string) string {
	if len(s.ConfigJSON) == 0 {
		return fallback
	}
	var m map[string]any
	if err := json.Unmarshal(s.ConfigJSON, &m); err != nil {
		return fallback
	}
	if v, ok := m[key].(string); ok && v != "" {
		return v
	}
	return fallback
}

type SystemAnnouncement struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Title      string    `gorm:"size:160;not null" json:"title"`
	Content    string    `gorm:"size:500;not null" json:"content"`
	Link       string    `gorm:"size:255;not null" json:"link"`
	SenderID   uint64    `gorm:"not null" json:"sender_id"`
	SenderName string    `gorm:"size:32;not null" json:"sender_name"`
	IsActive   bool      `gorm:"not null" json:"is_active"`
	CreatedAt  time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
}

type AnnouncementRead struct {
	UserID         uint64    `gorm:"primaryKey"`
	AnnouncementID uint64    `gorm:"primaryKey"`
	ReadAt         time.Time `gorm:"autoCreateTime:false;not null"`
}

type SiteSetting struct {
	KeyName   string    `gorm:"column:key_name;primaryKey;size:64"`
	Val       string    `gorm:"column:val;type:text;not null"`
	UpdatedAt time.Time `gorm:"autoUpdateTime:false;not null"`
}

type Report struct {
	ID         uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	ReporterID uint64     `gorm:"not null" json:"reporter_id"`
	TargetType string     `gorm:"size:16;not null" json:"target_type"`
	TargetID   uint64     `gorm:"not null" json:"target_id"`
	Reason     string     `gorm:"size:64;not null" json:"reason"`
	Detail     string     `gorm:"size:300;not null" json:"detail"`
	Status     int8       `gorm:"not null" json:"status"`
	HandlerID  *uint64    `json:"handler_id"`
	HandleNote string     `gorm:"size:255;not null" json:"handle_note"`
	CreatedAt  time.Time  `gorm:"autoCreateTime:false;not null" json:"created_at"`
	HandledAt  *time.Time `json:"handled_at"`

	Reporter      User   `gorm:"foreignKey:ReporterID" json:"reporter"`
	TargetSummary string `gorm:"-" json:"target_summary"`
	TargetLink    string `gorm:"-" json:"target_link"`
}

type UserFollow struct {
	FollowerID uint64    `gorm:"primaryKey"`
	FolloweeID uint64    `gorm:"primaryKey"`
	CreatedAt  time.Time `gorm:"autoCreateTime:false;not null"`
}

type FriendLink struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Name        string    `gorm:"size:64;not null" json:"name"`
	URL         string    `gorm:"size:255;not null" json:"url"`
	Description string    `gorm:"size:200;not null" json:"description"`
	SortOrder   int       `gorm:"not null" json:"sort_order"`
	IsActive    bool      `gorm:"not null" json:"is_active"`
	CreatedAt   time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
}

type PostTemplate struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Code      string    `gorm:"size:32;uniqueIndex;not null" json:"code"`
	Name      string    `gorm:"size:64;not null" json:"name"`
	Icon      string    `gorm:"size:64;not null" json:"icon"`
	TitleHint string    `gorm:"size:120;not null" json:"title_hint"`
	ContentMD string    `gorm:"column:content_md;type:text;not null" json:"content_md"`
	SortOrder int       `gorm:"not null" json:"sort_order"`
	IsActive  bool      `gorm:"not null" json:"is_active"`
	CreatedAt time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
	UpdatedAt time.Time `gorm:"autoUpdateTime:false;not null" json:"updated_at"`
}

// TableName 返回 PostTemplate 对应的数据表名。
func (PostTemplate) TableName() string { return "post_templates" }

type BoardCategory struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Code       string    `gorm:"size:32;uniqueIndex;not null" json:"code"`
	Name       string    `gorm:"size:64;not null" json:"name"`
	ShowOnHome bool      `gorm:"not null" json:"show_on_home"`
	SortOrder  int       `gorm:"not null" json:"sort_order"`
	IsActive   bool      `gorm:"not null" json:"is_active"`
	CreatedAt  time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
	UpdatedAt  time.Time `gorm:"autoUpdateTime:false;not null" json:"updated_at"`

	BoardsCount int64 `gorm:"-" json:"boards_count"`
}
