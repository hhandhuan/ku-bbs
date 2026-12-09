package model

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
	{Path: "/static/icons/site-1.svg", Label: "暖纸青绿"},
	{Path: "/static/icons/site-2.svg", Label: "现代晴蓝"},
	{Path: "/static/icons/site-3.svg", Label: "陶土琥珀"},
	{Path: "/static/icons/site-4.svg", Label: "竹影护眼"},
	{Path: "/static/icons/site-5.svg", Label: "羊皮书卷"},
	{Path: "/static/icons/site-6.svg", Label: "烟岚雾蓝"},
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
	{Icon: "bi-lightbulb", Label: "意见建议"},
	{Icon: "bi-fire", Label: "热门"},
	{Icon: "bi-compass", Label: "新手引导"},
	{Icon: "bi-award", Label: "精华"},
	{Icon: "bi-calendar-event", Label: "社区活动"},
	// 数码与硬件
	{Icon: "bi-laptop", Label: "笔记本"},
	{Icon: "bi-pc-display", Label: "台式装机"},
	{Icon: "bi-cpu", Label: "硬件"},
	{Icon: "bi-hdd-network", Label: "NAS/存储"},
	{Icon: "bi-router", Label: "路由器"},
	{Icon: "bi-keyboard", Label: "键盘"},
	{Icon: "bi-phone", Label: "手机数码"},
	{Icon: "bi-headphones", Label: "音频外设"},
	{Icon: "bi-tools", Label: "维修拆解"},
	{Icon: "bi-motherboard", Label: "主板电路"},
	// 开发与技术
	{Icon: "bi-terminal", Label: "Linux/运维"},
	{Icon: "bi-code-slash", Label: "编程开发"},
	{Icon: "bi-braces", Label: "后端开发"},
	{Icon: "bi-window-stack", Label: "前端网页"},
	{Icon: "bi-database", Label: "数据库"},
	{Icon: "bi-cloud", Label: "云计算"},
	{Icon: "bi-shield-lock", Label: "网络安全"},
	{Icon: "bi-git", Label: "开源项目"},
	{Icon: "bi-robot", Label: "人工智能"},
	{Icon: "bi-box-seam", Label: "软件工具"},
	// 生活与兴趣
	{Icon: "bi-cup-hot", Label: "茶馆闲聊"},
	{Icon: "bi-camera", Label: "摄影"},
	{Icon: "bi-controller", Label: "游戏"},
	{Icon: "bi-film", Label: "影视"},
	{Icon: "bi-music-note-beamed", Label: "音乐"},
	{Icon: "bi-book", Label: "阅读"},
	{Icon: "bi-airplane", Label: "旅行"},
	{Icon: "bi-bicycle", Label: "运动户外"},
	{Icon: "bi-bag-check", Label: "闲置交易"},
	{Icon: "bi-briefcase", Label: "职场求职"},
	{Icon: "bi-graph-up-arrow", Label: "理财"},
	{Icon: "bi-house-heart", Label: "居家生活"},
}

var BoardTones = []BoardToneOption{
	{Tone: "node-blue", Label: "蓝色"},
	{Tone: "node-teal", Label: "青绿"},
	{Tone: "node-indigo", Label: "靛蓝"},
	{Tone: "node-slate", Label: "灰色"},
	{Tone: "node-amber", Label: "橙色"},
	{Tone: "node-green", Label: "绿色"},
	{Tone: "node-rose", Label: "红色"},
}

var DefaultMedalSVGs = []DefaultSiteIcon{
	{Path: "/static/medals/medal-pioneer.svg", Label: "火箭"},
	{Path: "/static/medals/medal-owl.svg", Label: "夜鸮"},
	{Path: "/static/medals/medal-writer.svg", Label: "羽毛笔"},
	{Path: "/static/medals/medal-life.svg", Label: "相机"},
	{Path: "/static/medals/medal-helper.svg", Label: "盾牌"},
	{Path: "/static/medals/medal-patron.svg", Label: "钻石"},
}

var MedalIcons = []BoardIconOption{
	// 徽章
	{Icon: "bi-award-fill", Label: "勋章"},
	{Icon: "bi-trophy-fill", Label: "奖杯"},
	{Icon: "bi-gem", Label: "宝石"},
	{Icon: "bi-patch-check-fill", Label: "认证"},
	{Icon: "bi-star-fill", Label: "五角星"},
	{Icon: "bi-stars", Label: "双星"},
	{Icon: "bi-shield-fill-check", Label: "护盾"},
	{Icon: "bi-bookmark-star-fill", Label: "收藏"},
	// 互动
	{Icon: "bi-fire", Label: "火苗"},
	{Icon: "bi-lightning-charge-fill", Label: "闪电"},
	{Icon: "bi-rocket-takeoff-fill", Label: "火箭"},
	{Icon: "bi-heart-fill", Label: "爱心"},
	{Icon: "bi-hand-thumbs-up-fill", Label: "点赞"},
	{Icon: "bi-magic", Label: "魔棒"},
	{Icon: "bi-compass-fill", Label: "指南针"},
	{Icon: "bi-feather", Label: "羽毛"},
	// 自然
	{Icon: "bi-sun-fill", Label: "太阳"},
	{Icon: "bi-moon-stars-fill", Label: "月亮"},
	{Icon: "bi-cloud-sun-fill", Label: "晴云"},
	{Icon: "bi-snow2", Label: "雪花"},
	{Icon: "bi-flower1", Label: "花朵"},
	{Icon: "bi-tree-fill", Label: "树木"},
	{Icon: "bi-globe-americas", Label: "地球"},
	{Icon: "bi-droplet-fill", Label: "水滴"},
	// 兴趣
	{Icon: "bi-cup-hot-fill", Label: "热饮"},
	{Icon: "bi-camera-fill", Label: "相机"},
	{Icon: "bi-music-note-beamed", Label: "音符"},
	{Icon: "bi-book-half", Label: "书籍"},
	{Icon: "bi-controller", Label: "手柄"},
	{Icon: "bi-palette-fill", Label: "画板"},
}

var MedalTones = []BoardToneOption{
	{Tone: "medal-gold", Label: "金色"},
	{Tone: "medal-indigo", Label: "靛蓝"},
	{Tone: "medal-rose", Label: "红色"},
	{Tone: "medal-teal", Label: "青绿"},
	{Tone: "medal-green", Label: "绿色"},
	{Tone: "medal-slate", Label: "灰色"},
}

var DefaultAvatars = []DefaultAvatar{
	{Path: "/static/avatars/avatar-1.svg", Label: "头像 1"},
	{Path: "/static/avatars/avatar-2.svg", Label: "头像 2"},
	{Path: "/static/avatars/avatar-3.svg", Label: "头像 3"},
	{Path: "/static/avatars/avatar-4.svg", Label: "头像 4"},
	{Path: "/static/avatars/avatar-5.svg", Label: "头像 5"},
	{Path: "/static/avatars/avatar-6.svg", Label: "头像 6"},
	{Path: "/static/avatars/avatar-7.svg", Label: "头像 7"},
	{Path: "/static/avatars/avatar-8.svg", Label: "头像 8"},
}

var DefaultCovers = []DefaultCover{
	{ID: "p1", Path: "/static/covers/cover-p1.jpg", Label: "封面 1"},
	{ID: "p2", Path: "/static/covers/cover-p2.jpg", Label: "封面 2"},
	{ID: "p3", Path: "/static/covers/cover-p3.jpg", Label: "封面 3"},
	{ID: "p4", Path: "/static/covers/cover-p4.jpg", Label: "封面 4"},
	{ID: "p5", Path: "/static/covers/cover-p5.jpg", Label: "封面 5"},
	{ID: "p6", Path: "/static/covers/cover-p6.jpg", Label: "封面 6"},
	{ID: "p7", Path: "/static/covers/cover-p7.jpg", Label: "封面 7"},
	{ID: "p8", Path: "/static/covers/cover-p8.jpg", Label: "封面 8"},
	{ID: "p9", Path: "/static/covers/cover-p9.jpg", Label: "封面 9"},
}
