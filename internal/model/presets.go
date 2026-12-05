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

var MedalTones = []BoardToneOption{
	{Tone: "medal-gold", Label: "鎏金"},
	{Tone: "medal-indigo", Label: "靛蓝"},
	{Tone: "medal-rose", Label: "玫红"},
	{Tone: "medal-teal", Label: "青绿"},
	{Tone: "medal-green", Label: "翠绿"},
	{Tone: "medal-slate", Label: "冷灰"},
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
