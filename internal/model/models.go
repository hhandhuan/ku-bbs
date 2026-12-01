package model

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type DefaultAvatar struct {
	Path  string
	Label string
}

type DefaultCover struct {
	ID    string
	Path  string
	Label string
}

type DefaultSiteIcon struct {
	Path  string
	Label string
}

var DefaultSiteIcons = []DefaultSiteIcon{
	{Path: "/static/icons/site-1.svg", Label: "青瓷对话"},
	{Path: "/static/icons/site-2.svg", Label: "晴蓝棱镜"},
	{Path: "/static/icons/site-3.svg", Label: "暖阳山野"},
	{Path: "/static/icons/site-4.svg", Label: "极客终端"},
	{Path: "/static/icons/site-5.svg", Label: "书页灯塔"},
	{Path: "/static/icons/site-6.svg", Label: "星环星球"},
}

type BoardIconOption struct {
	Icon  string
	Label string
}

type BoardToneOption struct {
	Tone  string
	Label string
}

var BoardIcons = []BoardIconOption{
	// 站务与综合
	{Icon: "bi-megaphone", Label: "公告"},
	{Icon: "bi-chat-square-text", Label: "综合讨论"},
	{Icon: "bi-question-circle", Label: "问答求助"},
	{Icon: "bi-lightbulb", Label: "创意建议"},
	{Icon: "bi-fire", Label: "热门焦点"},
	{Icon: "bi-compass", Label: "新手引导"},
	{Icon: "bi-award", Label: "精华专栏"},
	{Icon: "bi-calendar-event", Label: "社区活动"},
	// 数码与硬件
	{Icon: "bi-laptop", Label: "笔记本"},
	{Icon: "bi-pc-display", Label: "台式装机"},
	{Icon: "bi-cpu", Label: "芯片硬件"},
	{Icon: "bi-hdd-network", Label: "NAS/存储"},
	{Icon: "bi-router", Label: "软路由"},
	{Icon: "bi-keyboard", Label: "机械键盘"},
	{Icon: "bi-phone", Label: "手机数码"},
	{Icon: "bi-headphones", Label: "音频外设"},
	{Icon: "bi-tools", Label: "维修拆解"},
	{Icon: "bi-motherboard", Label: "主板电路"},
	// 开发与极客
	{Icon: "bi-terminal", Label: "Linux/运维"},
	{Icon: "bi-code-slash", Label: "编程开发"},
	{Icon: "bi-braces", Label: "后端架构"},
	{Icon: "bi-window-stack", Label: "前端网页"},
	{Icon: "bi-database", Label: "数据库"},
	{Icon: "bi-cloud", Label: "云计算"},
	{Icon: "bi-shield-lock", Label: "网络安全"},
	{Icon: "bi-git", Label: "开源项目"},
	{Icon: "bi-robot", Label: "AI/自动化"},
	{Icon: "bi-box-seam", Label: "效率工具"},
	// 生活与兴趣
	{Icon: "bi-cup-hot", Label: "茶馆闲聊"},
	{Icon: "bi-camera", Label: "摄影胶片"},
	{Icon: "bi-controller", Label: "游戏主机"},
	{Icon: "bi-film", Label: "影音剧集"},
	{Icon: "bi-music-note-beamed", Label: "音乐"},
	{Icon: "bi-book", Label: "阅读书单"},
	{Icon: "bi-airplane", Label: "旅行出行"},
	{Icon: "bi-bicycle", Label: "运动户外"},
	{Icon: "bi-bag-check", Label: "跳蚤市场"},
	{Icon: "bi-briefcase", Label: "职场求职"},
	{Icon: "bi-graph-up-arrow", Label: "理财投资"},
	{Icon: "bi-house-heart", Label: "居家生活"},
}

var BoardTones = []BoardToneOption{
	{Tone: "node-blue", Label: "经典蓝"},
	{Tone: "node-teal", Label: "青绿"},
	{Tone: "node-indigo", Label: "靛蓝"},
	{Tone: "node-slate", Label: "冷灰"},
	{Tone: "node-amber", Label: "暖橙"},
	{Tone: "node-green", Label: "翠绿"},
	{Tone: "node-rose", Label: "玫红"},
}

var DefaultMedalSVGs = []DefaultSiteIcon{
	{Path: "/static/medals/medal-pioneer.svg", Label: "星际漫游"},
	{Path: "/static/medals/medal-owl.svg", Label: "夜航灯塔"},
	{Path: "/static/medals/medal-writer.svg", Label: "绯红羽翼"},
	{Path: "/static/medals/medal-life.svg", Label: "拾光快门"},
	{Path: "/static/medals/medal-helper.svg", Label: "翡翠之盾"},
	{Path: "/static/medals/medal-patron.svg", Label: "鎏金星钻"},
}

var MedalIcons = []BoardIconOption{
	// 荣誉与徽章
	{Icon: "bi-award-fill", Label: "荣誉勋章"},
	{Icon: "bi-trophy-fill", Label: "冠军奖杯"},
	{Icon: "bi-gem", Label: "璀璨宝石"},
	{Icon: "bi-patch-check-fill", Label: "认证徽章"},
	{Icon: "bi-star-fill", Label: "星耀之星"},
	{Icon: "bi-stars", Label: "闪耀星芒"},
	{Icon: "bi-shield-fill-check", Label: "社区守护"},
	{Icon: "bi-bookmark-star-fill", Label: "精华典藏"},
	// 热情与先锋
	{Icon: "bi-fire", Label: "热力全开"},
	{Icon: "bi-lightning-charge-fill", Label: "闪电先锋"},
	{Icon: "bi-rocket-takeoff-fill", Label: "探索先锋"},
	{Icon: "bi-heart-fill", Label: "热爱之心"},
	{Icon: "bi-hand-thumbs-up-fill", Label: "高赞达人"},
	{Icon: "bi-magic", Label: "灵感魔法"},
	{Icon: "bi-compass-fill", Label: "领航指南"},
	{Icon: "bi-feather", Label: "原创写手"},
	// 自然与星辰
	{Icon: "bi-sun-fill", Label: "暖阳向日"},
	{Icon: "bi-moon-stars-fill", Label: "深夜守望"},
	{Icon: "bi-cloud-sun-fill", Label: "晴云漫步"},
	{Icon: "bi-snow2", Label: "凛冬雪花"},
	{Icon: "bi-flower1", Label: "繁花似锦"},
	{Icon: "bi-tree-fill", Label: "常青之树"},
	{Icon: "bi-globe-americas", Label: "环球旅人"},
	{Icon: "bi-droplet-fill", Label: "清泉微澜"},
	// 兴趣与生活
	{Icon: "bi-cup-hot-fill", Label: "咖啡茶客"},
	{Icon: "bi-camera-fill", Label: "光影快门"},
	{Icon: "bi-music-note-beamed", Label: "旋律玩家"},
	{Icon: "bi-book-half", Label: "博览群书"},
	{Icon: "bi-controller", Label: "头号玩家"},
	{Icon: "bi-palette-fill", Label: "美学设计"},
}

var DefaultAvatars = []DefaultAvatar{
	{Path: "/static/avatars/avatar-1.svg", Label: "晴蓝日常"},
	{Path: "/static/avatars/avatar-2.svg", Label: "暖杏长发"},
	{Path: "/static/avatars/avatar-3.svg", Label: "青瓷微卷"},
	{Path: "/static/avatars/avatar-4.svg", Label: "绯樱短发"},
	{Path: "/static/avatars/avatar-5.svg", Label: "暮紫发带"},
	{Path: "/static/avatars/avatar-6.svg", Label: "雾绿丸子"},
	{Path: "/static/avatars/avatar-7.svg", Label: "琥珀卫衣"},
	{Path: "/static/avatars/avatar-8.svg", Label: "深海贝雷"},
}

var DefaultCovers = []DefaultCover{
	{ID: "p1", Path: "/static/covers/cover-p1.jpg", Label: "黑金微澜"},
	{ID: "p2", Path: "/static/covers/cover-p2.jpg", Label: "深邃星云"},
	{ID: "p3", Path: "/static/covers/cover-p3.jpg", Label: "赛博光束"},
	{ID: "p4", Path: "/static/covers/cover-p4.jpg", Label: "黑晶微粒"},
	{ID: "p5", Path: "/static/covers/cover-p5.jpg", Label: "紫宵波纹"},
	{ID: "p6", Path: "/static/covers/cover-p6.jpg", Label: "微澜黑曜"},
	{ID: "p7", Path: "/static/covers/cover-p7.jpg", Label: "深海幽蓝"},
	{ID: "p8", Path: "/static/covers/cover-p8.jpg", Label: "熔岩流光"},
	{ID: "p9", Path: "/static/covers/cover-p9.jpg", Label: "暮色涟漪"},
}

type User struct {
	ID              uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Username        string     `gorm:"size:32;uniqueIndex;not null" json:"username"`
	Email           string     `gorm:"size:128;uniqueIndex;not null" json:"email"`
	PasswordHash    string     `gorm:"size:255;not null" json:"-"`
	Avatar          string     `gorm:"size:128;not null" json:"avatar"`
	Cover           string     `gorm:"size:255;not null" json:"cover"`
	CoverPosY       int        `gorm:"not null;default:50" json:"cover_pos_y"`
	RoleTitle       string     `gorm:"size:32;not null" json:"role_title"`
	IsAdmin         bool       `gorm:"not null" json:"is_admin"`
	Bio             string     `gorm:"size:255;not null" json:"bio"`
	Signature       string     `gorm:"size:255;not null" json:"signature"`
	Coins               uint       `gorm:"not null" json:"coins"`
	Reputation          uint       `gorm:"not null" json:"reputation"`
	EquippedAchievement string     `gorm:"size:32;not null" json:"equipped_achievement"`
	PinnedThreadID      *uint64    `json:"pinned_thread_id"`
	Status              int8       `gorm:"not null" json:"status"`
	LastLoginAt     *time.Time `json:"last_login_at"`
	CreatedAt       time.Time  `gorm:"autoCreateTime:false;not null" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"autoUpdateTime:false;not null" json:"updated_at"`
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

type Board struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Slug        string    `gorm:"size:64;uniqueIndex;not null" json:"slug"`
	GroupName   string    `gorm:"size:64;not null" json:"group_name"`
	Category    string    `gorm:"size:32;not null" json:"category"`
	Name        string    `gorm:"size:64;not null" json:"name"`
	Description string    `gorm:"size:255;not null" json:"description"`
	Notice      string    `gorm:"size:500;not null" json:"notice"`
	Icon        string    `gorm:"size:64;not null" json:"icon"`
	Tone        string    `gorm:"size:32;not null" json:"tone"`
	SortOrder   int       `gorm:"not null" json:"sort_order"`
	TopicsCount uint      `gorm:"not null" json:"topics_count"`
	IsHidden    bool      `gorm:"not null" json:"is_hidden"`
	CreatedAt   time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
	UpdatedAt   time.Time `gorm:"autoUpdateTime:false;not null" json:"updated_at"`

	TodayCount int64  `gorm:"-" json:"today_count"`
	Followed   bool   `gorm:"-" json:"followed"`
	LatestPost string `gorm:"-" json:"latest_post"`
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

var MedalTones = []BoardToneOption{
	{Tone: "medal-gold", Label: "鎏金"},
	{Tone: "medal-indigo", Label: "靛蓝"},
	{Tone: "medal-rose", Label: "玫红"},
	{Tone: "medal-teal", Label: "青绿"},
	{Tone: "medal-green", Label: "翠绿"},
	{Tone: "medal-slate", Label: "冷灰"},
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

type UserLevel struct {
	Level             int       `gorm:"primaryKey;autoIncrement:false" json:"level"`
	Name              string    `gorm:"size:32;not null" json:"name"`
	MinReputation     uint      `gorm:"not null" json:"min_reputation"`
	Tone              string    `gorm:"size:32;not null" json:"tone"`
	AvatarDiscount    int       `gorm:"not null;default:100" json:"avatar_discount"`
	CoverDiscount     int       `gorm:"not null;default:100" json:"cover_discount"`
	CheckinBonusCoins int       `gorm:"not null;default:0" json:"checkin_bonus_coins"`
	UpdatedAt         time.Time `gorm:"autoUpdateTime:false;not null" json:"updated_at"`
}

// TableName 指定 UserLevel 模型对应的数据库表名。
func (UserLevel) TableName() string {
	return "user_levels"
}

type LevelToneOption struct {
	Tone  string
	Label string
}

var LevelTones = []LevelToneOption{
	{Tone: "lv-slate", Label: "清灰"},
	{Tone: "lv-teal", Label: "青碧"},
	{Tone: "lv-blue", Label: "晴蓝"},
	{Tone: "lv-indigo", Label: "靛青"},
	{Tone: "lv-purple", Label: "暮紫"},
	{Tone: "lv-amber", Label: "琥珀"},
	{Tone: "lv-rose", Label: "绯红"},
	{Tone: "lv-gold", Label: "鎏金"},
}

type LevelProgress struct {
	Current    UserLevel
	Next       *UserLevel
	CurrentRep uint
	NeedRep    uint
	Percent    int
	IsMax      bool
}

// DefaultUserLevels 返回系统内置的默认用户等级配置列表。
func DefaultUserLevels() []UserLevel {
	return []UserLevel{
		{Level: 1, Name: "初来乍到", MinReputation: 0, Tone: "lv-slate", AvatarDiscount: 100, CoverDiscount: 100, CheckinBonusCoins: 0},
		{Level: 2, Name: "社区新人", MinReputation: 15, Tone: "lv-teal", AvatarDiscount: 100, CoverDiscount: 100, CheckinBonusCoins: 1},
		{Level: 3, Name: "活跃坛友", MinReputation: 50, Tone: "lv-blue", AvatarDiscount: 50, CoverDiscount: 100, CheckinBonusCoins: 2},
		{Level: 4, Name: "资深玩家", MinReputation: 120, Tone: "lv-indigo", AvatarDiscount: 50, CoverDiscount: 50, CheckinBonusCoins: 3},
		{Level: 5, Name: "社区中坚", MinReputation: 250, Tone: "lv-purple", AvatarDiscount: 0, CoverDiscount: 50, CheckinBonusCoins: 4},
		{Level: 6, Name: "坛中名宿", MinReputation: 500, Tone: "lv-amber", AvatarDiscount: 0, CoverDiscount: 0, CheckinBonusCoins: 5},
		{Level: 7, Name: "一代宗师", MinReputation: 1000, Tone: "lv-rose", AvatarDiscount: 0, CoverDiscount: 0, CheckinBonusCoins: 6},
		{Level: 8, Name: "传奇元老", MinReputation: 2000, Tone: "lv-gold", AvatarDiscount: 0, CoverDiscount: 0, CheckinBonusCoins: 8},
	}
}

var (
	levelsMu     sync.RWMutex
	activeLevels = DefaultUserLevels()
)

// ActiveLevels 线程安全地返回当前生效的用户等级配置副本。
func ActiveLevels() []UserLevel {
	levelsMu.RLock()
	defer levelsMu.RUnlock()
	out := make([]UserLevel, len(activeLevels))
	copy(out, activeLevels)
	return out
}

// SetActiveLevels 按等级升序排序并线程安全地更新当前生效的用户等级配置。
func SetActiveLevels(levels []UserLevel) {
	if len(levels) == 0 {
		return
	}
	cp := make([]UserLevel, len(levels))
	copy(cp, levels)
	sort.Slice(cp, func(i, j int) bool { return cp[i].Level < cp[j].Level })
	levelsMu.Lock()
	activeLevels = cp
	levelsMu.Unlock()
}

// LevelForReputation 根据威望值匹配并返回对应的最高用户等级配置。
func LevelForReputation(rep uint) UserLevel {
	levels := ActiveLevels()
	cur := levels[0]
	for _, lv := range levels {
		if rep >= lv.MinReputation {
			cur = lv
		}
	}
	return cur
}

// EffectiveUploadCost 根据基础费用与折扣百分比计算四舍五入后的实际上传费用。
func EffectiveUploadCost(baseCost, discountPct int) int {
	if baseCost <= 0 || discountPct <= 0 {
		return 0
	}
	if discountPct >= 100 {
		return baseCost
	}
	return (baseCost*discountPct + 50) / 100
}

// LevelInfo 返回用户当前威望值对应的等级完整信息。
func (u User) LevelInfo() UserLevel {
	return LevelForReputation(u.Reputation)
}

// Level 返回用户当前的数字等级。
func (u User) Level() int {
	return u.LevelInfo().Level
}

// LevelLabel 返回用户当前等级的展示标签（如 "LV1 初来乍到"）。
func (u User) LevelLabel() string {
	info := u.LevelInfo()
	return fmt.Sprintf("LV%d %s", info.Level, info.Name)
}

// LevelTone 返回用户当前等级对应的徽章色调样式名。
func (u User) LevelTone() string {
	tone := u.LevelInfo().Tone
	if tone == "" {
		return "lv-slate"
	}
	return tone
}

// LevelProgress 计算并返回用户当前等级及距离下一等级的威望进度。
func (u User) LevelProgress() LevelProgress {
	levels := ActiveLevels()
	curIdx := 0
	for i, lv := range levels {
		if u.Reputation >= lv.MinReputation {
			curIdx = i
		}
	}
	cur := levels[curIdx]
	if curIdx+1 >= len(levels) {
		return LevelProgress{
			Current:    cur,
			CurrentRep: u.Reputation,
			Percent:    100,
			IsMax:      true,
		}
	}
	next := levels[curIdx+1]
	span := int(next.MinReputation) - int(cur.MinReputation)
	gained := int(u.Reputation) - int(cur.MinReputation)
	pct := 100
	if span > 0 {
		pct = gained * 100 / span
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
	}
	var need uint
	if next.MinReputation > u.Reputation {
		need = next.MinReputation - u.Reputation
	}
	return LevelProgress{
		Current:    cur,
		Next:       &next,
		CurrentRep: u.Reputation,
		NeedRep:    need,
		Percent:    pct,
		IsMax:      false,
	}
}

// PerkSummary 汇总并返回该等级包含的头像、封面折扣与签到加成权益文案。
func (l UserLevel) PerkSummary() string {
	parts := make([]string, 0, 3)
	if l.AvatarDiscount == 0 {
		parts = append(parts, "自定义头像免费")
	} else if l.AvatarDiscount < 100 {
		parts = append(parts, fmt.Sprintf("头像上传 %.1f 折", float64(l.AvatarDiscount)/10))
	}
	if l.CoverDiscount == 0 {
		parts = append(parts, "自定义封面免费")
	} else if l.CoverDiscount < 100 {
		parts = append(parts, fmt.Sprintf("封面上传 %.1f 折", float64(l.CoverDiscount)/10))
	}
	if l.CheckinBonusCoins > 0 {
		parts = append(parts, fmt.Sprintf("签到额外 +%d 币", l.CheckinBonusCoins))
	}
	if len(parts) == 0 {
		return "基础社区互动权限"
	}
	res := parts[0]
	for i := 1; i < len(parts); i++ {
		res += " · " + parts[i]
	}
	return res
}

// AvatarFrameClass 为高等级用户（LV6 及以上）返回对应的荣誉头像框 CSS 类名。
func (u User) AvatarFrameClass() string {
	switch lv := u.Level(); {
	case lv >= 8:
		return "forum-avatar-frame-gold"
	case lv == 7:
		return "forum-avatar-frame-rose"
	case lv == 6:
		return "forum-avatar-frame-amber"
	default:
		return ""
	}
}

// AchievementMetricOption 描述后台可选的成就自动解锁指标类型。
type AchievementMetricOption struct {
	Code  string
	Label string
	Unit  string
}

var AchievementMetrics = []AchievementMetricOption{
	{Code: "user_id_lte", Label: "成员编号 ≤", Unit: "号"},
	{Code: "threads_count", Label: "发表主题 ≥", Unit: "篇"},
	{Code: "digest_count", Label: "精华主题 ≥", Unit: "篇"},
	{Code: "best_answers", Label: "最佳答案 ≥", Unit: "次"},
	{Code: "total_likes", Label: "累计获赞 ≥", Unit: "次"},
	{Code: "checkin_streak", Label: "连续签到 ≥", Unit: "天"},
	{Code: "reputation", Label: "社区威望 ≥", Unit: "点"},
	{Code: "followers_count", Label: "拥有粉丝 ≥", Unit: "位"},
	{Code: "manual", Label: "特殊纪念（不自动解锁）", Unit: ""},
}

// Achievement 定义可由后台动态管理的社区荣誉成就配置。
type Achievement struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Code        string    `gorm:"size:32;uniqueIndex;not null" json:"code"`
	Name        string    `gorm:"size:32;not null" json:"name"`
	Description string    `gorm:"size:255;not null" json:"description"`
	Icon        string    `gorm:"size:255;not null" json:"icon"`
	Tone        string    `gorm:"size:32;not null" json:"tone"`
	Metric      string    `gorm:"size:32;not null" json:"metric"`
	Threshold   uint      `gorm:"not null" json:"threshold"`
	SortOrder   int       `gorm:"not null" json:"sort_order"`
	IsActive    bool      `gorm:"not null" json:"is_active"`
	CreatedAt   time.Time `gorm:"autoCreateTime:false;not null" json:"created_at"`
	UpdatedAt   time.Time `gorm:"autoUpdateTime:false;not null" json:"updated_at"`
}

// TableName 指定 Achievement 模型对应的数据库表名。
func (Achievement) TableName() string { return "achievements" }

// IsImageIcon 判断成就图标是否为图片路径或外部图片 URL。
func (a Achievement) IsImageIcon() bool {
	return strings.HasPrefix(a.Icon, "/") || strings.HasPrefix(a.Icon, "http://") || strings.HasPrefix(a.Icon, "https://")
}

// IsBootstrapIcon 判断成就图标是否为 Bootstrap Icons 类名。
func (a Achievement) IsBootstrapIcon() bool {
	return strings.HasPrefix(a.Icon, "bi-")
}

// PedestalTone 返回成就展台对应的渐变底座配色类名。
func (a Achievement) PedestalTone() string {
	if strings.HasPrefix(a.Tone, "medal-") {
		return "pedestal-" + strings.TrimPrefix(a.Tone, "medal-")
	}
	return "pedestal-gold"
}

// MetricSummary 返回人类可读的成就解锁条件摘要。
func (a Achievement) MetricSummary() string {
	for _, opt := range AchievementMetrics {
		if opt.Code == a.Metric {
			if opt.Code == "manual" {
				return opt.Label
			}
			return fmt.Sprintf("%s %d %s", opt.Label, a.Threshold, opt.Unit)
		}
	}
	return a.Description
}

// DefaultAchievements 返回系统内置的 8 项默认荣誉成就配置。
func DefaultAchievements() []Achievement {
	return []Achievement{
		{Code: "founder", Name: "创始元老", Description: "前 100 号注册成员", Icon: "/static/medals/medal-patron.svg", Tone: "medal-gold", Metric: "user_id_lte", Threshold: 100, SortOrder: 10, IsActive: true},
		{Code: "first_post", Name: "首帖破冰", Description: "发表第 1 篇社区主题", Icon: "/static/medals/medal-pioneer.svg", Tone: "medal-indigo", Metric: "threads_count", Threshold: 1, SortOrder: 20, IsActive: true},
		{Code: "digest_writer", Name: "精华写手", Description: "至少 1 篇主题入选精华", Icon: "/static/medals/medal-writer.svg", Tone: "medal-rose", Metric: "digest_count", Threshold: 1, SortOrder: 30, IsActive: true},
		{Code: "helpful_solver", Name: "热心解答", Description: "累计 3 次回复被采纳为最佳答案", Icon: "/static/medals/medal-helper.svg", Tone: "medal-teal", Metric: "best_answers", Threshold: 3, SortOrder: 40, IsActive: true},
		{Code: "popular_author", Name: "高赞作者", Description: "主题与回复累计获赞达到 20 次", Icon: "bi-heart-fill", Tone: "medal-rose", Metric: "total_likes", Threshold: 20, SortOrder: 50, IsActive: true},
		{Code: "streak_7", Name: "持之以恒", Description: "连续签到达到 7 天", Icon: "/static/medals/medal-owl.svg", Tone: "medal-slate", Metric: "checkin_streak", Threshold: 7, SortOrder: 60, IsActive: true},
		{Code: "reputation_250", Name: "社区中坚", Description: "社区威望达到 250", Icon: "bi-trophy-fill", Tone: "medal-gold", Metric: "reputation", Threshold: 250, SortOrder: 70, IsActive: true},
		{Code: "social_star", Name: "人气坛友", Description: "拥有至少 5 位社区粉丝", Icon: "/static/medals/medal-life.svg", Tone: "medal-green", Metric: "followers_count", Threshold: 5, SortOrder: 80, IsActive: true},
	}
}

var (
	achievementsMu     sync.RWMutex
	activeAchievements = DefaultAchievements()
)

// ActiveAchievements 返回当前内存缓存中的有效荣誉成就列表副本。
func ActiveAchievements() []Achievement {
	achievementsMu.RLock()
	defer achievementsMu.RUnlock()
	out := make([]Achievement, len(activeAchievements))
	copy(out, activeAchievements)
	return out
}

// SetActiveAchievements 用数据库最新配置刷新内存中的荣誉成就列表缓存。
func SetActiveAchievements(list []Achievement) {
	if len(list) == 0 {
		return
	}
	cp := make([]Achievement, len(list))
	copy(cp, list)
	sort.Slice(cp, func(i, j int) bool {
		if cp[i].SortOrder != cp[j].SortOrder {
			return cp[i].SortOrder < cp[j].SortOrder
		}
		return cp[i].ID < cp[j].ID
	})
	achievementsMu.Lock()
	activeAchievements = cp
	achievementsMu.Unlock()
}

// FindAchievement 按成就编码查找并返回对应的成就定义，未找到时返回 nil。
func FindAchievement(code string) *Achievement {
	achievementsMu.RLock()
	defer achievementsMu.RUnlock()
	for i := range activeAchievements {
		if activeAchievements[i].Code == code {
			cp := activeAchievements[i]
			return &cp
		}
	}
	return nil
}

// EquippedAchievementDef 返回用户当前佩戴的成就定义，未佩戴或已停用时返回 nil。
func (u User) EquippedAchievementDef() *Achievement {
	if u.EquippedAchievement == "" {
		return nil
	}
	return FindAchievement(u.EquippedAchievement)
}

// BadgeVariants 管理后台可选的等级/成就徽章填充风格（克制耐看的社区三档风格）。
var BadgeVariants = []RoleTagOption{
	{Value: "soft", Label: "柔和浅底"},
	{Value: "outline", Label: "极简描边"},
	{Value: "solid", Label: "沉稳实色"},
}

// LevelBadgeIcons 管理后台可选的等级徽章前缀图标。
var LevelBadgeIcons = []BoardIconOption{
	{Icon: "none", Label: "纯文字"},
	{Icon: "bi-award-fill", Label: "勋章"},
	{Icon: "bi-shield-fill", Label: "盾牌"},
	{Icon: "bi-star-fill", Label: "星标"},
	{Icon: "bi-lightning-fill", Label: "闪电"},
}

// LevelBadgeConfig 定义全站等级徽章的动态视觉样式配置（存储于 site_settings[level_badge_style]）。
type LevelBadgeConfig struct {
	Variant     string `json:"variant"`      // soft / outline / solid
	Shape       string `json:"shape"`        // rounded / pill / square
	Icon        string `json:"icon"`         // none / bi-*
	CompactName bool   `json:"compact_name"` // 帖内紧凑场景是否一并显示等级称号
}

// AchievementBadgeConfig 定义全站荣誉成就佩戴徽章的动态视觉样式配置（存储于 site_settings[achievement_badge_style]）。
type AchievementBadgeConfig struct {
	Variant  string `json:"variant"`   // soft / outline / solid
	Shape    string `json:"shape"`     // pill / rounded / square
	ShowIcon bool   `json:"show_icon"` // 是否展示成就图标
	Shimmer  bool   `json:"shimmer"`   // 鎏金成就微弱流光开关（默认关闭）
}

var (
	levelBadgeCfgMu     sync.RWMutex
	activeLevelBadgeCfg = DefaultLevelBadgeConfig()

	achBadgeCfgMu     sync.RWMutex
	activeAchBadgeCfg = DefaultAchievementBadgeConfig()
)

// DefaultLevelBadgeConfig 返回系统默认的等级徽章全局样式配置。
func DefaultLevelBadgeConfig() LevelBadgeConfig {
	return LevelBadgeConfig{
		Variant:     "soft",
		Shape:       "rounded",
		Icon:        "none",
		CompactName: false,
	}
}

// ActiveLevelBadgeConfig 返回当前生效的等级徽章全局样式配置。
func ActiveLevelBadgeConfig() LevelBadgeConfig {
	levelBadgeCfgMu.RLock()
	defer levelBadgeCfgMu.RUnlock()
	return activeLevelBadgeCfg
}

// SetLevelBadgeConfig 更新内存中缓存的等级徽章全局样式配置。
func SetLevelBadgeConfig(cfg LevelBadgeConfig) {
	if cfg.Variant != "soft" && cfg.Variant != "outline" && cfg.Variant != "solid" {
		cfg.Variant = "soft"
	}
	if cfg.Shape != "rounded" && cfg.Shape != "pill" && cfg.Shape != "square" {
		cfg.Shape = "rounded"
	}
	if cfg.Icon == "" {
		cfg.Icon = "none"
	}
	levelBadgeCfgMu.Lock()
	activeLevelBadgeCfg = cfg
	levelBadgeCfgMu.Unlock()
}

// ApplyLevelBadgeConfigJSON 从 JSON 字符串解析并刷新等级徽章全局样式配置。
func ApplyLevelBadgeConfigJSON(raw string) {
	cfg := DefaultLevelBadgeConfig()
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	SetLevelBadgeConfig(cfg)
}

// DefaultAchievementBadgeConfig 返回系统默认的成就徽章全局样式配置。
func DefaultAchievementBadgeConfig() AchievementBadgeConfig {
	return AchievementBadgeConfig{
		Variant:  "soft",
		Shape:    "pill",
		ShowIcon: true,
		Shimmer:  false,
	}
}

// ActiveAchievementBadgeConfig 返回当前生效的成就徽章全局样式配置。
func ActiveAchievementBadgeConfig() AchievementBadgeConfig {
	achBadgeCfgMu.RLock()
	defer achBadgeCfgMu.RUnlock()
	return activeAchBadgeCfg
}

// SetAchievementBadgeConfig 更新内存中缓存的成就徽章全局样式配置。
func SetAchievementBadgeConfig(cfg AchievementBadgeConfig) {
	if cfg.Variant != "soft" && cfg.Variant != "outline" && cfg.Variant != "solid" {
		cfg.Variant = "soft"
	}
	if cfg.Shape != "pill" && cfg.Shape != "rounded" && cfg.Shape != "square" {
		cfg.Shape = "pill"
	}
	achBadgeCfgMu.Lock()
	activeAchBadgeCfg = cfg
	achBadgeCfgMu.Unlock()
}

// ApplyAchievementBadgeConfigJSON 从 JSON 字符串解析并刷新成就徽章全局样式配置。
func ApplyAchievementBadgeConfigJSON(raw string) {
	cfg := DefaultAchievementBadgeConfig()
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	SetAchievementBadgeConfig(cfg)
}

// LevelBadgeClass 返回用户当前等级徽章的完整 CSS 类名（色阶 + 风格 + 形态）。
func (u User) LevelBadgeClass() string {
	return formatLevelBadgeClass(u.LevelTone())
}

// LevelBadgeIcon 返回等级徽章的前缀图标类名，纯文字模式返回空串。
func (u User) LevelBadgeIcon() string {
	icon := ActiveLevelBadgeConfig().Icon
	if icon == "none" {
		return ""
	}
	return icon
}

// LevelCompactLabel 返回帖内等紧凑场景的等级文案（根据后台设置显示 "LV5" 或 "LV5 社区中坚"）。
func (u User) LevelCompactLabel() string {
	if ActiveLevelBadgeConfig().CompactName {
		return u.LevelLabel()
	}
	return fmt.Sprintf("LV%d", u.Level())
}

// BadgeClass 返回该等级配置在后台表格与预览中的完整 CSS 类名。
func (l UserLevel) BadgeClass() string {
	tone := l.Tone
	if tone == "" {
		tone = "lv-slate"
	}
	return formatLevelBadgeClass(tone)
}

// BadgeIcon 返回该等级徽章当前生效的前缀图标类名。
func (l UserLevel) BadgeIcon() string {
	icon := ActiveLevelBadgeConfig().Icon
	if icon == "none" {
		return ""
	}
	return icon
}

// formatLevelBadgeClass 组合等级色阶与全局风格/形态类名。
func formatLevelBadgeClass(tone string) string {
	cfg := ActiveLevelBadgeConfig()
	parts := []string{tone}
	if cfg.Variant != "" && cfg.Variant != "soft" {
		parts = append(parts, "lv-var-"+cfg.Variant)
	}
	if cfg.Shape != "" && cfg.Shape != "rounded" {
		parts = append(parts, "lv-shape-"+cfg.Shape)
	}
	return strings.Join(parts, " ")
}

// BadgeClass 返回成就佩戴徽章的完整 CSS 类名（配色 + 风格 + 形态 + 流光开关）。
func (a Achievement) BadgeClass() string {
	cfg := ActiveAchievementBadgeConfig()
	tone := a.Tone
	if tone == "" {
		tone = "medal-gold"
	}
	parts := []string{tone}
	if cfg.Variant != "" && cfg.Variant != "soft" {
		parts = append(parts, "medal-var-"+cfg.Variant)
	}
	if cfg.Shape != "" && cfg.Shape != "pill" {
		parts = append(parts, "medal-shape-"+cfg.Shape)
	}
	if cfg.Shimmer && tone == "medal-gold" {
		parts = append(parts, "medal-shimmer")
	}
	return strings.Join(parts, " ")
}

// ShowBadgeIcon 返回成就佩戴徽章是否显示图标。
func (a Achievement) ShowBadgeIcon() bool {
	return ActiveAchievementBadgeConfig().ShowIcon
}

// RoleTagConfig 定义全站自定义头衔的动态视觉样式配置（存储于 shop_items[custom_role].config_json）。
type RoleTagConfig struct {
	StyleMode string `json:"style_mode"` // auto / level / achievement / fixed
	Tone      string `json:"tone"`       // fixed 模式或默认兜底配色
	Icon      string `json:"icon"`       // auto / none / bi-*
	Shape     string `json:"shape"`      // rounded / pill / square
	Glow      bool   `json:"glow"`       // 是否启用高阶高光质感
}

// RoleTagOption 描述管理后台自定义头衔样式的单选项。
type RoleTagOption struct {
	Value string
	Label string
}

// RoleTagModes 管理后台可选的自定义头衔配色联动模式。
var RoleTagModes = []RoleTagOption{
	{Value: "auto", Label: "智能联动（管理员 > 成就 > 等级）"},
	{Value: "level", Label: "仅跟随当前等级色阶"},
	{Value: "achievement", Label: "优先跟随已佩戴荣誉成就"},
	{Value: "fixed", Label: "全站统一固定样式"},
}

// RoleTagTones 管理后台可选的自定义头衔配色方案。
var RoleTagTones = []BoardToneOption{
	{Tone: "role-admin", Label: "玫金"},
	{Tone: "role-gold", Label: "鎏金"},
	{Tone: "role-amber", Label: "琥珀"},
	{Tone: "role-rose", Label: "玫红"},
	{Tone: "role-purple", Label: "紫韵"},
	{Tone: "role-indigo", Label: "靛蓝"},
	{Tone: "role-blue", Label: "天蓝"},
	{Tone: "role-teal", Label: "青绿"},
	{Tone: "role-green", Label: "翠绿"},
	{Tone: "role-slate", Label: "冷灰"},
}

// RoleTagIcons 管理后台可选的自定义头衔前缀图标。
var RoleTagIcons = []BoardIconOption{
	{Icon: "auto", Label: "自动匹配"},
	{Icon: "none", Label: "无图标"},
	{Icon: "bi-tag-fill", Label: "标签"},
	{Icon: "bi-stars", Label: "星辉"},
	{Icon: "bi-gem", Label: "宝石"},
	{Icon: "bi-award-fill", Label: "勋章"},
	{Icon: "bi-shield-fill-check", Label: "盾牌"},
	{Icon: "bi-patch-check-fill", Label: "认证"},
	{Icon: "bi-lightning-fill", Label: "闪电"},
	{Icon: "bi-fire", Label: "烈焰"},
	{Icon: "bi-trophy-fill", Label: "奖杯"},
	{Icon: "bi-heart-fill", Label: "红心"},
}

// RoleTagShapes 管理后台可选的自定义头衔边框形态。
var RoleTagShapes = []RoleTagOption{
	{Value: "rounded", Label: "经典微圆角"},
	{Value: "pill", Label: "胶囊圆角"},
	{Value: "square", Label: "利落直角"},
}

var (
	roleTagCfgMu     sync.RWMutex
	activeRoleTagCfg = DefaultRoleTagConfig()
)

// DefaultRoleTagConfig 返回系统默认的自定义头衔样式配置。
func DefaultRoleTagConfig() RoleTagConfig {
	return RoleTagConfig{
		StyleMode: "auto",
		Tone:      "role-indigo",
		Icon:      "auto",
		Shape:     "rounded",
		Glow:      true,
	}
}

// ActiveRoleTagConfig 返回当前生效的自定义头衔全局样式配置。
func ActiveRoleTagConfig() RoleTagConfig {
	roleTagCfgMu.RLock()
	defer roleTagCfgMu.RUnlock()
	return activeRoleTagCfg
}

// SetRoleTagConfig 更新内存中缓存的自定义头衔全局样式配置。
func SetRoleTagConfig(cfg RoleTagConfig) {
	def := DefaultRoleTagConfig()
	if cfg.StyleMode != "auto" && cfg.StyleMode != "level" && cfg.StyleMode != "achievement" && cfg.StyleMode != "fixed" {
		cfg.StyleMode = def.StyleMode
	}
	if !strings.HasPrefix(cfg.Tone, "role-") {
		cfg.Tone = def.Tone
	}
	if cfg.Icon == "" {
		cfg.Icon = def.Icon
	}
	if cfg.Shape != "rounded" && cfg.Shape != "pill" && cfg.Shape != "square" {
		cfg.Shape = def.Shape
	}
	roleTagCfgMu.Lock()
	activeRoleTagCfg = cfg
	roleTagCfgMu.Unlock()
}

// ApplyRoleTagConfigJSON 从商城道具 custom_role 的 config_json 解析并刷新自定义头衔全局样式配置。
func ApplyRoleTagConfigJSON(raw json.RawMessage) {
	cfg := DefaultRoleTagConfig()
	if len(raw) > 0 {
		var m map[string]any
		if json.Unmarshal(raw, &m) == nil {
			if v, ok := m["style_mode"].(string); ok && v != "" {
				cfg.StyleMode = v
			}
			if v, ok := m["tone"].(string); ok && v != "" {
				cfg.Tone = v
			}
			if v, ok := m["icon"].(string); ok && v != "" {
				cfg.Icon = v
			}
			if v, ok := m["shape"].(string); ok && v != "" {
				cfg.Shape = v
			}
			if v, ok := m["glow"].(bool); ok {
				cfg.Glow = v
			}
		}
	}
	SetRoleTagConfig(cfg)
}

// RoleTagTone 根据后台样式配置以及管理员身份、当前佩戴荣誉成就或社区等级，返回自定义头衔的配色类名。
func (u User) RoleTagTone() string {
	cfg := ActiveRoleTagConfig()
	switch cfg.StyleMode {
	case "fixed":
		return cfg.Tone
	case "level":
		lvTone := u.LevelTone()
		if strings.HasPrefix(lvTone, "lv-") {
			return "role-" + strings.TrimPrefix(lvTone, "lv-")
		}
		return cfg.Tone
	case "achievement":
		if ach := u.EquippedAchievementDef(); ach != nil {
			if strings.HasPrefix(ach.Tone, "medal-") {
				return "role-" + strings.TrimPrefix(ach.Tone, "medal-")
			}
			return "role-gold"
		}
		return cfg.Tone
	default: // auto
		if u.IsAdmin {
			return "role-admin"
		}
		if ach := u.EquippedAchievementDef(); ach != nil {
			if strings.HasPrefix(ach.Tone, "medal-") {
				return "role-" + strings.TrimPrefix(ach.Tone, "medal-")
			}
			return "role-gold"
		}
		lvTone := u.LevelTone()
		if strings.HasPrefix(lvTone, "lv-") {
			return "role-" + strings.TrimPrefix(lvTone, "lv-")
		}
		return cfg.Tone
	}
}

// RoleTagClass 返回自定义头衔的完整样式类名（配色 + 形态 + 阶梯质感修饰）。
func (u User) RoleTagClass() string {
	cfg := ActiveRoleTagConfig()
	parts := []string{u.RoleTagTone()}
	switch cfg.Shape {
	case "pill":
		parts = append(parts, "role-shape-pill")
	case "square":
		parts = append(parts, "role-shape-square")
	}
	if cfg.Glow {
		ach := u.EquippedAchievementDef()
		lv := u.Level()
		switch {
		case cfg.StyleMode == "fixed" || u.IsAdmin || lv >= 7 || (ach != nil && ach.Tone == "medal-gold"):
			parts = append(parts, "role-tier-high")
		case lv >= 4 || ach != nil:
			parts = append(parts, "role-tier-mid")
		}
	}
	return strings.Join(parts, " ")
}

// RoleTagIcon 根据后台图标配置及身份、佩戴成就与当前等级返回头衔前缀图标类名，隐藏时返回空串。
func (u User) RoleTagIcon() string {
	cfg := ActiveRoleTagConfig()
	switch cfg.Icon {
	case "none":
		return ""
	case "", "auto":
		if u.IsAdmin {
			return "bi-shield-fill-check"
		}
		if u.EquippedAchievementDef() != nil {
			return "bi-stars"
		}
		lv := u.Level()
		if lv >= 7 {
			return "bi-gem"
		}
		if lv >= 4 {
			return "bi-award-fill"
		}
		return "bi-tag-fill"
	default:
		return cfg.Icon
	}
}

// RoleTagSourceLabel 返回头衔当前视觉样式的跟随来源说明，用于商城预览展示。
func (u User) RoleTagSourceLabel() string {
	cfg := ActiveRoleTagConfig()
	switch cfg.StyleMode {
	case "fixed":
		return "站点统一专属样式"
	case "level":
		return fmt.Sprintf("当前等级 %s 色阶", u.LevelLabel())
	case "achievement":
		if ach := u.EquippedAchievementDef(); ach != nil {
			return fmt.Sprintf("成就「%s」主题色", ach.Name)
		}
		return "站点默认主题色"
	default:
		if u.IsAdmin {
			return "管理员专属徽记"
		}
		if ach := u.EquippedAchievementDef(); ach != nil {
			return fmt.Sprintf("成就「%s」主题色", ach.Name)
		}
		return fmt.Sprintf("当前等级 %s 色阶", u.LevelLabel())
	}
}

// IsPinnedThread 判断指定主题 ID 是否为用户个人主页置顶的主题。
func (u User) IsPinnedThread(threadID uint64) bool {
	return u.PinnedThreadID != nil && *u.PinnedThreadID == threadID
}

type UserAchievement struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID     uint64    `gorm:"uniqueIndex:uk_user_achievements_user_code;index;not null" json:"user_id"`
	Code       string    `gorm:"size:32;uniqueIndex:uk_user_achievements_user_code;not null" json:"code"`
	UnlockedAt time.Time `gorm:"autoCreateTime:false;not null" json:"unlocked_at"`
}

// TableName 指定 UserAchievement 模型对应的数据库表名。
func (UserAchievement) TableName() string {
	return "user_achievements"
}
