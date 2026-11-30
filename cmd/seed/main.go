package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"log"
	"math/rand"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"kubbsv2/internal/config"
	"kubbsv2/internal/database"
	"kubbsv2/internal/model"
)

const (
	totalUsers   = 5000
	totalThreads = 5000
	minReplies   = 10
	maxReplies   = 100
)

func main() {
	cfgPath := flag.String("config", "configs/config.yaml", "path to config file")
	flag.Parse()

	start := time.Now()
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	gormDB, err := database.NewMySQL(cfg.MySQL, false)
	if err != nil {
		log.Fatalf("connect mysql: %v", err)
	}
	sqlDB, err := gormDB.DB()
	if err != nil {
		log.Fatalf("sql db: %v", err)
	}
	rdb, err := database.NewRedis(cfg.Redis)
	if err != nil {
		log.Fatalf("connect redis: %v", err)
	}
	defer rdb.Close()

	ctx := context.Background()
	now := time.Now()
	rng := rand.New(rand.NewSource(20261129))

	// 1. Clear Redis kubbs:* keys
	log.Println("[1/10] 清理 Redis 缓存...")
	var cursor uint64
	for {
		keys, next, err := rdb.Scan(ctx, cursor, "kubbs:*", 500).Result()
		if err != nil {
			break
		}
		if len(keys) > 0 {
			_ = rdb.Del(ctx, keys...).Err()
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}

	// 2. Truncate all tables
	log.Println("[2/10] 清空 MySQL 所有数据表...")
	tables := []string{
		"announcement_reads", "system_announcements", "audit_logs",
		"board_follows", "board_moderators", "bookmarks", "coin_logs",
		"direct_messages", "friend_links", "invite_codes", "notifications",
		"poll_votes", "poll_options", "polls", "reply_likes", "replies",
		"reports", "role_permissions", "user_roles", "roles", "permissions",
		"thread_likes", "threads", "user_achievements", "user_follows",
		"user_medals", "medals", "shop_items", "site_settings", "user_levels",
		"ad_slots", "boards", "board_categories", "users",
	}
	mustExec(sqlDB, "SET FOREIGN_KEY_CHECKS = 0")
	for _, t := range tables {
		mustExec(sqlDB, "TRUNCATE TABLE `"+t+"`")
	}
	mustExec(sqlDB, "SET FOREIGN_KEY_CHECKS = 1")

	// 3. Seed base RBAC, site_settings, user_levels, boards, shop, ads, links
	log.Println("[3/10] 初始化基础配置（RBAC / 等级 / 版块 / 商城 / 友链 / 广告位）...")
	seedBaseConfigs(sqlDB, now)

	// 4. Seed 5,000 users (ID=1 is super admin)
	log.Printf("[4/10] 生成 %d 名真实风格用户（ID=1 为超级管理员）...\n", totalUsers)
	adminHashBytes, _ := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
	userHashBytes, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
	userJoinTimes := seedUsers(sqlDB, rng, now, string(adminHashBytes), string(userHashBytes))

	// Assign roles: ID=1 super_admin, ID=2..4 moderator, ID=5..6 operator
	nowStr := now.Format("2006-01-02 15:04:05")
	mustExec(sqlDB, `INSERT INTO user_roles (user_id, role_id, created_at) VALUES
		(1, 1, ?), (2, 2, ?), (3, 2, ?), (4, 2, ?), (5, 3, ?), (6, 3, ?)`,
		nowStr, nowStr, nowStr, nowStr, nowStr, nowStr)

	// 5. Seed 5,000 threads
	log.Printf("[5/10] 生成 %d 篇社区主题...\n", totalThreads)
	threadInfos := seedThreads(sqlDB, rng, now)

	// 6. Seed 10~100 replies per thread (~275,000 replies)
	log.Printf("[6/10] 为每篇主题生成 %d~%d 条真实风格回复...\n", minReplies, maxReplies)
	totalReplies := seedRepliesAndSyncThreads(sqlDB, rng, now, threadInfos)
	log.Printf("      已写入 %d 条回复并同步主题统计。\n", totalReplies)

	// 7. Seed polls (~80 threads)
	log.Println("[7/10] 生成社区投票与投票记录...")
	seedPolls(sqlDB, rng, now, threadInfos)

	// 8. Seed likes, bookmarks, follows, medals, achievements, pinned threads
	log.Println("[8/10] 生成点赞、收藏、关注、勋章、成就与主页代表作...")
	seedSocialAndHonor(sqlDB, rng, now, threadInfos, userJoinTimes)

	// 9. Seed coin logs, notifications, DMs, announcements, reports, invites, audit logs
	log.Println("[9/10] 生成铜币流水、签到历史、通知、私信、举报与审计日志...")
	seedActivityAndOps(sqlDB, rng, now, threadInfos)

	// 10. Seed recent 10 days of Redis check-in bitmaps
	log.Println("[10/10] 写入近 10 天 Redis 签到记录...")
	seedRedisCheckins(ctx, rdb, rng, now)

	log.Printf("全部完成！共耗时 %v（用户 %d / 主题 %d / 回复 %d）\n",
		time.Since(start).Round(time.Millisecond), totalUsers, totalThreads, totalReplies)
	log.Println("超级管理员账号：admin / admin123（ID=1），普通测试用户密码统一为：123456")
}

func mustExec(db *sql.DB, query string, args ...any) {
	if _, err := db.Exec(query, args...); err != nil {
		log.Fatalf("exec failed: %v\nSQL: %s", err, query)
	}
}

func seedBaseConfigs(db *sql.DB, now time.Time) {
	ts := now.Format("2006-01-02 15:04:05")

	// Roles
	mustExec(db, `INSERT INTO roles (id, code, name, description, created_at) VALUES
		(1, 'super_admin', '超级管理员', '拥有社区所有后台管理与权限分配能力', ?),
		(2, 'moderator',   '社区版主',   '负责日常用户管理、主题加精置顶与举报审核', ?),
		(3, 'operator',    '社区运营',   '负责版块、积分商城、广告位与站点运营配置', ?)`, ts, ts, ts)

	// Permissions
	mustExec(db, `INSERT INTO permissions (id, code, group_name, name, description, created_at) VALUES
		(1, 'admin.dashboard',      '总览', '访问后台总览', '允许进入管理后台并查看核心统计面板', ?),
		(2, 'admin.users.view',     '用户', '查看用户列表', '允许检索与浏览注册用户数据', ?),
		(3, 'admin.users.manage',   '用户', '管理用户与铜币', '允许禁言/封禁用户、调整铜币与分配角色', ?),
		(4, 'admin.threads.manage', '内容', '管理社区主题', '允许置顶、加精、锁定与删除主题', ?),
		(5, 'admin.boards.manage',  '运营', '管理社区版块', '允许新增、编辑、排序与隐藏版块', ?),
		(6, 'admin.ads.manage',     '运营', '运营与站点配置', '允许管理广告位、商城、友链、等级与站点设置', ?),
		(7, 'admin.rbac.manage',    '系统', '权限节点配置', '允许配置角色与权限节点的绑定关系', ?),
		(8, 'admin.logs.view',      '系统', '查看操作日志', '允许检索与审计后台管理操作日志', ?)`,
		ts, ts, ts, ts, ts, ts, ts, ts)

	mustExec(db, `INSERT INTO role_permissions (role_id, permission_id, created_at)
		SELECT 1, id, ? FROM permissions`, ts)
	mustExec(db, `INSERT INTO role_permissions (role_id, permission_id, created_at)
		VALUES (2,1,?),(2,2,?),(2,3,?),(2,4,?),(2,8,?),(3,1,?),(3,5,?),(3,6,?)`,
		ts, ts, ts, ts, ts, ts, ts, ts)

	// Site settings
	mustExec(db, `INSERT INTO site_settings (key_name, val, updated_at) VALUES
		('site_name', 'KuBBS 酷坛', ?),
		('site_announcement', '欢迎来到 KuBBS 酷坛！理性交流、友善互助，发帖前请先看对应版块版规。', ?),
		('require_invite_code', '0', ?),
		('post_coins', '10', ?),
		('reply_coins', '2', ?),
		('checkin_coins', '5', ?),
		('streak_7_bonus', '20', ?),
		('sensitive_mode', 'block', ?),
		('sensitive_words', '代开发票\n博彩推广\n刷单兼职', ?),
		('avatar_upload_coins', '20', ?),
		('cover_upload_coins', '30', ?),
		('footer_text', 'KuBBS 酷坛 · 回归纯粹交流的中文社区', ?)`,
		ts, ts, ts, ts, ts, ts, ts, ts, ts, ts, ts, ts)

	// User levels
	for _, lv := range model.DefaultUserLevels() {
		mustExec(db, `INSERT INTO user_levels (level, name, min_reputation, tone, avatar_discount, cover_discount, checkin_bonus_coins, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			lv.Level, lv.Name, lv.MinReputation, lv.Tone, lv.AvatarDiscount, lv.CoverDiscount, lv.CheckinBonusCoins, ts)
	}

	// Board categories
	mustExec(db, `INSERT INTO board_categories (id, code, name, sort_order, show_on_home, is_active, created_at, updated_at) VALUES
		(1, 'official', '站务公告', 10, 1, 1, ?, ?),
		(2, 'hardware', '数码硬件', 20, 1, 1, ?, ?),
		(3, 'dev',      '编程开发', 30, 1, 1, ?, ?),
		(4, 'life',     '生活随笔', 40, 1, 1, ?, ?)`,
		ts, ts, ts, ts, ts, ts, ts, ts)

	// 12 Boards
	boards := []struct {
		id       int
		slug     string
		group    string
		cat      string
		name     string
		desc     string
		notice   string
		icon     string
		tone     string
		sortOrd  int
	}{
		{1, "announce", "站务公告", "official", "站务与反馈", "社区更新公告、功能建议与问题反馈", "反馈 Bug 请尽量附带截图和复现步骤。", "bi-megaphone", "node-blue", 10},
		{2, "laptop", "数码硬件", "hardware", "笔电与 ThinkPad", "笔记本选购、清灰升级、续航实测与二手机避坑", "求推荐本子请注明预算、用途和重量要求。", "bi-laptop", "node-slate", 20},
		{3, "pc-gear", "数码硬件", "hardware", "装机与外设", "DIY 台式机配置单、显示器、机械键盘与桌面搭配", "发配置单建议附上总预算和主要游戏/软件。", "bi-keyboard", "node-amber", 30},
		{4, "homelab", "数码硬件", "hardware", "NAS 与软路由", "All in One、黑群晖、OpenWrt、内网穿透与低功耗折腾", "折腾有风险，重要数据记得做好异地冷备。", "bi-hdd-network", "node-teal", 40},
		{5, "backend", "编程开发", "dev", "Go 与后端架构", "Go、Java、MySQL、Redis、高并发与工程实战", "贴报错信息请用代码块并去掉敏感配置。", "bi-braces", "node-indigo", 50},
		{6, "frontend", "编程开发", "dev", "前端与设计", "TypeScript、Vue/React、CSS 动效与独立产品 UI", "欢迎分享个人开源项目和页面重构心得。", "bi-window-stack", "node-blue", 60},
		{7, "linux-ops", "编程开发", "dev", "Linux 与运维", "Debian/Ubuntu、Docker、Nginx、Shell 脚本与自托管", "分享脚本前请测试环境兼容性。", "bi-terminal", "node-green", 70},
		{8, "qa-bounty", "编程开发", "dev", "问答与悬赏", "疑难杂症互助区，支持设置铜币悬赏与采纳最佳答案", "问题解决后别忘了采纳最佳答案感谢热心坛友。", "bi-question-circle", "node-rose", 80},
		{9, "photo", "生活随笔", "life", "摄影与胶片", "扫街、风光、胶片冲扫、镜头点评与后期调色", "晒图欢迎附上机身镜头和拍摄地点。", "bi-camera", "node-amber", 90},
		{10, "teahouse", "生活随笔", "life", "水区茶馆", "日常摸鱼、职场吐槽、美食咖啡与随手记录", "轻松灌水，禁止人身攻击与引战。", "bi-cup-hot", "node-teal", 100},
		{11, "market", "生活随笔", "life", "二手跳蚤", "个人闲置数码、外设、书籍转让与求购", "仅限个人自用闲置，交易请走正规担保平台。", "bi-bag-check", "node-green", 110},
		{12, "reading", "生活随笔", "life", "读书与影音", "好书推荐、播客、电影剧集与年度片单", "剧透内容请提前标明，照顾还没看的朋友。", "bi-book", "node-indigo", 120},
	}
	for _, b := range boards {
		mustExec(db, `INSERT INTO boards (id, slug, group_name, category, name, description, notice, icon, tone, sort_order, topics_count, is_hidden, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, ?)`,
			b.id, b.slug, b.group, b.cat, b.name, b.desc, b.notice, b.icon, b.tone, b.sortOrd, ts, ts)
	}

	// Medals (6)
	mustExec(db, `INSERT INTO medals (id, code, name, icon, tone, price, description, sort_order, is_active, created_at) VALUES
		(1, 'm-pioneer', '探索先锋', 'bi-rocket-takeoff-fill', 'medal-indigo', 30, '颁给勇于尝试新事物、乐于分享前沿见解的社区成员。', 10, 1, ?),
		(2, 'm-owl',     '深夜守望', 'bi-moon-stars-fill',     'medal-slate',  20, '深夜依然活跃在社区交流与创作的夜猫子伙伴。', 20, 1, ?),
		(3, 'm-writer',  '原创写手', 'bi-feather',             'medal-rose',   40, '坚持高质量原创分享与深度讨论的内容创作者。', 30, 1, ?),
		(4, 'm-life',    '光影生活', 'bi-camera-fill',         'medal-teal',   35, '用镜头与文字定格日常美好瞬间的生活记录者。', 40, 1, ?),
		(5, 'm-helper',  '热心答主', 'bi-award-fill',          'medal-green',  50, '乐于在讨论区排忧解难、真诚互助的社区中坚。', 50, 1, ?),
		(6, 'm-patron',  '社区元老', 'bi-gem',                 'medal-gold',   80, '象征长期陪伴与卓越贡献的鎏金纪念勋章，全站高亮展示。', 60, 1, ?)`,
		ts, ts, ts, ts, ts, ts)

	// Shop items (4)
	mustExec(db, `INSERT INTO shop_items (id, code, name, icon, tone, price, description, config_json, sort_order, is_active, created_at, updated_at) VALUES
		(1, 'boost',         '主题置顶卡',     'bi-arrow-up-circle-fill',   'node-blue',  30,  '将任意一篇未置顶主题置顶一段时间，到期自动取消置顶。', '{"hours":24,"max_slots":3}', 10, 1, ?, ?),
		(2, 'custom_role',   '自定义头衔卡',   'bi-person-badge-fill',      'node-amber', 60,  '修改用户名旁的专属头衔，全站帖子与主页即时生效。',     '{"min_len":2,"max_len":8}',  20, 1, ?, ?),
		(3, 'invite_code',   '社区注册邀请码', 'bi-ticket-perforated-fill', 'node-green', 100, '生成一枚专属注册邀请码，可分享给好友免审核加入社区。', '{"prefix":"KUBBS"}',         30, 1, ?, ?),
		(4, 'retro_checkin', '每日签到补签卡', 'bi-calendar-plus-fill',     'node-teal',  20,  '支持补签近 3 天内漏签日期（每月限用 3 次，不可早于注册日），守护连续签到记录。', '{"max_days_ago":3,"monthly_limit":3}', 40, 1, ?, ?)`,
		ts, ts, ts, ts, ts, ts, ts, ts)

	// Ad slots (2)
	mustExec(db, `INSERT INTO ad_slots (id, slot_key, variant, tag, badge, headline, title, description, cta_text, target_url, is_active, created_at, updated_at) VALUES
		(1, 'sidebar-card', 'card', '社区推荐', '积分商城', '铜币兑换专属荣誉', '欢迎体验 KuBBS 社区积分商城', '签到、发帖与解答问题赚取铜币，兑换专属勋章、自定义头衔与主页封面。', '逛逛商城', '/shop', 1, ?, ?),
		(2, 'thread-inline', 'banner', '社区提示', '', '', '发帖提问可用「铜币悬赏」加速获得解答', '遇到棘手技术或硬件问题？开启悬赏后采纳最佳答案将自动打赏给热心坛友。', '去发帖', '/new', 1, ?, ?)`, ts, ts, ts, ts)

	// Friend links (4)
	mustExec(db, `INSERT INTO friend_links (id, name, url, description, sort_order, is_active, created_at) VALUES
		(1, 'Go 官方文档', 'https://go.dev', 'Go 语言官方网站与标准库文档', 10, 1, ?),
		(2, 'V2EX 创意社区', 'https://www.v2ex.com', '创意工作者们的社区', 20, 1, ?),
		(3, 'MDN Web Docs', 'https://developer.mozilla.org', '前端开发权威技术文档', 30, 1, ?),
		(4, 'Linux 中国', 'https://linux.cn', '开源与 Linux 资讯分享', 40, 1, ?)`, ts, ts, ts, ts)
}

func seedUsers(db *sql.DB, rng *rand.Rand, now time.Time, adminHash, userHash string) []time.Time {
	adj := []string{
		"老", "小", "阿", "大", "北漂", "熬夜", "摸鱼", "冰美式", "深海", "微风", "半夜", "周末",
		"隔壁", "胶片", "焊武", "海鲜", "退休", "社恐", "早睡", "橘猫", "咖啡", "秋风", "清茶", "山野",
		"西二旗", "张江", "南山", "天河", "光谷", "滨江", "成都", "杭州", "苏州", "青岛", "厦门", "南京",
		"Think", "Linux", "Go", "Rust", "Vim", "Arch", "K8s", "NAS", "Mac", "Pixel", "Sony", "Fuji",
	}
	noun := []string{
		"张", "王", "李", "陈", "周", "林", "赵", "吴", "强", "杰", "明", "涛", "磊", "浩", "洋", "峰",
		"鱼", "猫", "狗", "鸟", "熊", "狐", "鹿", "鲸", "树", "云", "风", "雨", "星", "月", "茶", "豆",
		"码农", "运维", "玩家", "保安", "厨子", "司机", "摄影", "书虫", "极客", "木匠", "电工", "学生",
		"boy", "dev", "ops", "cat", "fox", "fan", "pro", "lab", "man", "kid", "hub", "box",
	}
	bios := []string{
		"平时写点业务代码，周末折腾家里那台旧服务器。",
		"笔记本重度依赖，键盘手感比啥都重要。",
		"上班摸鱼逛论坛，下班回家陪猫发呆。",
		"正在从零学习 Go 和 Linux，大佬们多指教。",
		"胶片废片制造机，一年拍十卷九卷过曝。",
		"海鲜市场捡漏爱好者，主打一个花小钱办大事。",
		"全栈打工人，咖啡续命，能不加班尽量不加。",
		"佛系潜水党，看到好贴点个赞留个言。",
		"NAS 仓鼠党，硬盘永远差最后一块。",
		"喜欢读书、跑步、喝手冲，偶尔分享点生活碎片。",
		"硬件小白，来论坛抄配置单的。",
		"写了十年后端，现在只想把代码写得简单点。",
		"通勤一小时全靠刷帖子打发时间。",
		"折腾软路由掉过无数次坑，欢迎交流。",
		"这位坛友很低调，还没有填写个人简介。",
	}
	sigs := []string{
		"能跑的代码千万别乱改",
		"省到就是赚到",
		"慢一点也没关系",
		"今天准点下班了吗",
		"早睡早起，多喝热水",
		"折腾不止，热爱不息",
		"下班前千万别发版",
		"猫比代码难懂",
		"保持好奇，保持清醒",
		"少买设备，多出片",
		"数据无价，记得备份",
		"Sent from KuBBS v2.0",
	}
	roles := []string{"注册会员", "注册会员", "注册会员", "活跃坛友", "硬件玩家", "全栈打工人", "茶馆常客", "老本玩家", "摄影菜鸟", "运维老哥"}

	usedNames := make(map[string]bool, totalUsers+10)
	usedNames["admin"] = true
	joinTimes := make([]time.Time, totalUsers+1)

	const batchSize = 500
	var b strings.Builder
	args := make([]any, 0, batchSize*16)
	inBatch := 0

	flush := func() {
		if inBatch == 0 {
			return
		}
		q := `INSERT INTO users (id, username, email, password_hash, avatar, cover, cover_pos_y, role_title, is_admin, bio, signature, coins, reputation, equipped_medal_id, equipped_achievement, pinned_thread_id, status, last_login_at, created_at, updated_at) VALUES ` + b.String()
		mustExec(db, q, args...)
		b.Reset()
		args = args[:0]
		inBatch = 0
	}

	for id := 1; id <= totalUsers; id++ {
		var username, email, passHash, roleTitle, bio, sig, avatar, cover, equipAch string
		var isAdmin int
		var coins, rep uint
		var coverPosY int
		var equipMedal any = nil
		var joined time.Time

		if id == 1 {
			username = "admin"
			email = "admin@kubbs.dev"
			passHash = adminHash
			avatar = model.DefaultAvatars[2].Path
			cover = model.DefaultCovers[0].Path
			coverPosY = 48
			roleTitle = "超级管理员"
			isAdmin = 1
			bio = "KuBBS 酷坛站长，日常维护社区秩序与功能迭代，有建议欢迎随时私信或发帖反馈。"
			sig = "回归纯粹交流，认真做好每一个细节"
			coins = 9999
			rep = 2680
			equipMedal = uint64(6)
			equipAch = "founder"
			joined = now.AddDate(0, -18, 0)
		} else {
			for attempt := 0; attempt < 20; attempt++ {
				cand := adj[rng.Intn(len(adj))] + noun[rng.Intn(len(noun))]
				if attempt > 0 || rng.Intn(10) < 6 {
					cand += fmt.Sprintf("%d", rng.Intn(990)+10)
				}
				if !usedNames[cand] && len([]rune(cand)) <= 16 {
					username = cand
					usedNames[cand] = true
					break
				}
			}
			if username == "" {
				username = fmt.Sprintf("坛友_%d", id)
				usedNames[username] = true
			}
			email = fmt.Sprintf("u%d@kubbs.local", id)
			passHash = userHash
			avatar = model.DefaultAvatars[rng.Intn(len(model.DefaultAvatars))].Path
			cover = model.DefaultCovers[rng.Intn(len(model.DefaultCovers))].Path
			coverPosY = 35 + rng.Intn(35)
			roleTitle = roles[rng.Intn(len(roles))]
			if id <= 4 {
				roleTitle = "社区版主"
			} else if id <= 6 {
				roleTitle = "社区运营"
			}
			bio = bios[rng.Intn(len(bios))]
			sig = sigs[rng.Intn(len(sigs))]

			// Power-law reputation distribution so leaderboard & levels look natural
			r := rng.Intn(1000)
			switch {
			case r < 5:
				rep = uint(2000 + rng.Intn(1200)) // LV8 (~25 users)
			case r < 20:
				rep = uint(1000 + rng.Intn(980)) // LV7
			case r < 55:
				rep = uint(500 + rng.Intn(490)) // LV6
			case r < 140:
				rep = uint(250 + rng.Intn(240)) // LV5
			case r < 280:
				rep = uint(120 + rng.Intn(125)) // LV4
			case r < 520:
				rep = uint(50 + rng.Intn(68)) // LV3
			case r < 780:
				rep = uint(15 + rng.Intn(34)) // LV2
			default:
				rep = uint(5 + rng.Intn(10)) // LV1
			}
			coins = uint(40 + int(rep)/2 + rng.Intn(320))
			if id <= 100 {
				joined = now.Add(-time.Duration(365+rng.Intn(180)) * 24 * time.Hour)
			} else {
				joined = now.Add(-time.Duration(1+rng.Intn(360)) * 24 * time.Hour)
			}
		}
		joinTimes[id] = joined
		lastLogin := joined.Add(time.Duration(rng.Intn(int(now.Sub(joined).Hours())+1)) * time.Hour)
		if lastLogin.After(now) {
			lastLogin = now
		}

		if inBatch > 0 {
			b.WriteByte(',')
		}
		b.WriteString("(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1,?,?,?)")
		args = append(args,
			uint64(id), username, email, passHash, avatar, cover, coverPosY,
			roleTitle, isAdmin, bio, sig, coins, rep, equipMedal, equipAch, nil,
			lastLogin.Format("2006-01-02 15:04:05"),
			joined.Format("2006-01-02 15:04:05"),
			lastLogin.Format("2006-01-02 15:04:05"),
		)
		inBatch++
		if inBatch >= batchSize {
			flush()
		}
	}
	flush()
	return joinTimes
}

type threadMeta struct {
	ID         uint64
	BoardID    uint64
	UserID     uint64
	CreatedAt  time.Time
	ReplyCount int
	HasBounty  bool
	IsQA       bool
	IsDigest   bool
}

func seedThreads(db *sql.DB, rng *rand.Rand, now time.Time) []threadMeta {
	type boardTemplates struct {
		boardID uint64
		tags    []string
		titles  []string
		bodies  []string
	}

	tpls := []boardTemplates{
		{1, []string{"公告", "建议", "反馈", "版本更新"},
			[]string{
				"关于社区近期升级个人主页封面与等级权益的说明",
				"建议增加帖子回复「只看楼主」和按赞排序功能",
				"新版签到日历和补签卡用着挺顺手，提两个小优化",
				"手机端夜间模式下代码块对比度可以再调高一点吗",
				"反馈一下：刚才传大图的时候提示超过 5MB，能不能自动压缩下",
				"站务区报个到，老坛友回来看看新版界面",
			},
			[]string{
				"这两天把新版个人主页封面、成就墙和排行榜都逛了一遍，整体比之前清爽很多。\n\n顺手提两个小建议：\n1. 手机端看长贴的时候希望能直接点「只看楼主」；\n2. 排行榜希望能按月或者按版块筛选。\n\n辛苦站长了，论坛越做越好！",
				"欢迎大家体验新版本功能！目前已经上线了 9 款默认封面、自定义封面上传、LV1~LV8 等级特权以及每日签到补签卡。\n\n使用过程中遇到任何显示错位或 Bug，直接在本帖下方回复即可，我会逐条跟进修复。",
			},
		},
		{2, []string{"ThinkPad", "笔记本", "续航", "清灰", "二手"},
			[]string{
				"预算 4500 左右收二手 ThinkPad T14 Gen3 还是直接上全新锐龙本？",
				"自己给服役四年的 X1 Carbon 换了霍尼韦尔相变片，满载降了 12 度",
				"求推荐一台 14 寸轻薄本，主要写代码+偶尔剪辑，续航要稳 8 小时",
				"MacBook Air M3 16+512 用了半年，说几个真实槽点和真香点",
				"旧笔记本加装 32G 内存后风扇老是狂转，排查了半天居然是 BIOS 电源策略",
				"有没有还在用老款 X230 / T480 的兄弟？来晒晒你们的战损成色",
				"618 蹲守轻薄本，OLED 屏幕看久了代码到底累不累眼？",
			},
			[]string{
				"手头这台老本子用了快四年，最近开十几个浏览器标签加上 IDE 风扇就起飞，键盘面烫手。\n\n周末拆开一看原厂硅脂早就干成粉末了，清完灰换上 7950 相变片，顺便把电池也换了一块。\n\n实测烤机温度从 96 度降到 83 度，日常办公基本听不到风扇声，感觉又能再战三年。",
				"最近打算换一台主力开发本，预算 5000 以内，不打游戏，主要诉求：\n- 键盘手感别太拉垮\n- 至少 32G 内存（或者支持自己扩展）\n- 续航能撑住出门半天不带充电器\n\n各位用过同类机型的坛友给点真实体验参考下，谢谢！",
			},
		},
		{3, []string{"装机", "机械键盘", "显示器", "桌面", "性价比"},
			[]string{
				"6000 预算纯黑无光静音装机单，麻烦各位老哥帮忙看看有没有踩雷",
				"从红轴换到静音茶轴用了两周，办公室打字终于不怕被同事瞪了",
				"27 寸 4K 显示器开启 150% 缩放，看字细腻度确实回不去了",
				"桌面理线折腾了一整个周日，终于把桌底那一团网线和插排藏干净了",
				"显卡价格现在到底算不算稳了？4060Ti 16G 跑本地模型够用吗",
				"百元档客制化键盘现在卷成这样了吗，到手实测声音居然挺闷的",
			},
			[]string{
				"自己配了一套 6000 出头的静音主机，不玩灯污染，主打一个安静稳定：\n- CPU：13600KF 散片\n- 主板：B760M 重炮手\n- 内存：32G DDR5 6000\n- 固态：致态 TiPlus7100 2T\n- 电源：650W 金牌全模组\n\n大家帮忙瞅瞅散热和机箱风道还有没有优化空间？",
				"以前一直觉得 27 寸 2K 够用了，前几天去朋友家看了一眼 4K 屏的文字锐度，回来直接下单换了。\n\n写代码和看文档真的舒服太多，唯一缺点是老软件缩放偶尔发虚，调一下兼容性设置基本能解决。",
			},
		},
		{4, []string{"NAS", "软路由", "Docker", "OpenWrt", "内网穿透"},
			[]string{
				"N100 小主机跑 PVE + OpenWrt + 飞牛/黑群晖，整机待机功耗才 11W",
				"家里宽带没有公网 IPv4 了，改用 IPv6 + Tailscale 远程访问体验分享",
				"四盘位 NAS 到底组 RAID5 还是 Basic + 重要照片异地备份？",
				"海鲜市场 380 块捡了个二手 J4125 准系统，搭完家庭影音库真香",
				"群晖 Docker 拉镜像超时折腾了一晚上，整理几个目前可用的配置思路",
				"UPS 断电保护真的别省，昨晚小区突然跳闸多亏它自动安全关机",
			},
			[]string{
				"折腾了一周把家里的网络和存储理顺了，一台 N100 迷你主机装 PVE，里面跑了软路由、HomeAssistant 和相册备份。\n\n实测带两块 3.5 寸企业盘日常待机也就 18W 左右，一个月电费不到十块钱，全家手机照片自动备份再也不用买云盘会员了。",
				"没有公网 IP 之后试了几种方案，最后还是觉得 Tailscale 最省心，手机和电脑装完客户端几乎零配置就能连回家里的内网服务。\n\n就是直连打洞偶尔受运营商 NAT 类型影响，自己在便宜云服务器上搭了个中继节点，延迟稳在 30ms 以内。",
			},
		},
		{5, []string{"Go", "MySQL", "Redis", "后端", "踩坑"},
			[]string{
				"Go 项目线上偶发连接池打满，排查半天发现是 HTTP Body 没关",
				"MySQL 8.0 单表 500 万行深度分页优化记录：从 2.4 秒降到 18 毫秒",
				"Redis Bitmap 做每日签到和连续签到统计，内存省得离谱",
				"单体架构还是微服务？十人以内小团队血泪教训复盘",
				"写 Go 三年总结的几个 struct 和 error 处理习惯，越简单越好维护",
				"高并发扣款防超卖，到底用悲观锁 FOR UPDATE 还是乐观锁条件更新？",
			},
			[]string{
				"昨天下午测试环境压测的时候发现 goroutine 数量一路飙升，pprof 一看全卡在下游 HTTP 请求上。\n\n翻代码发现有个工具函数在 status != 200 的分支里直接 return 了，忘了 `defer resp.Body.Close()`，导致底层 TCP 连接一直没法复用。\n\n记个笔记提醒自己，以后写 HTTP 客户端必须先判 err 再紧跟 defer Close。",
				"线上有个列表页翻到第 200 页就慢得要死，Explain 一看 `LIMIT 4000, 20` 回表扫描了太多无用行。\n\n改成基于自增主键的游标分页（或者先子查询覆盖索引拿到 ID 再关联查明细）之后，耗时直接掉到 20ms 以内，CPU 负载也平了。",
			},
		},
		{6, []string{"前端", "CSS", "Vue", "TypeScript", "UI设计"},
			[]string{
				"放弃复杂框架，用纯服务端模板 + Bootstrap 5 写社区居然这么丝滑",
				"做暗黑模式（Dark Mode）踩过的坑：别只把背景改成纯黑 #000",
				"独立开发者怎么做不显廉价的卡片阴影和字体层级？分享几个 CSS 变量",
				"TypeScript 写久了反而怀念轻量原生 JS，几十行代码解决交互真爽",
				"表单防抖和草稿自动保存，用 localStorage 几行代码就能大幅提升体验",
			},
			[]string{
				"以前做暗黑模式总喜欢直接上纯黑背景配纯白文字，结果看十分钟眼睛就花。\n\n后来改成深蓝灰 `#0b1120` 打底、卡片用 `#111827`、边框用低透明度冷灰，正文用 `#e2e8f0` 而不是纯白，整个界面质感立刻柔和很多。",
				"很多后台和社区页面其实根本不需要重型 SPA，服务端直出首屏秒开，配合局部 fetch 异步刷新和 Toast 提示，维护成本低一半，SEO 也天然友好。",
			},
		},
		{7, []string{"Linux", "Docker", "Nginx", "运维", "自托管"},
			[]string{
				"一台 2C2G 的轻量云服务器上跑了 6 个自托管服务，内存优化配置分享",
				"Nginx 开启 gzip + 静态资源强缓存后，小水管服务器打开快了三倍",
				"分享一个用了三年的 MySQL 自动备份 + 定时清理脚本",
				"从 CentOS 迁到 Debian 12 半年体验：稳得让人忘记它的存在",
				"Docker 容器日志把 40G 系统盘撑爆了，记得全局配 max-size！",
			},
			[]string{
				"早上收到告警说磁盘使用率 99%，登录上去 `du -sh` 一查，好家伙，一个跑了半年的容器 json-file 日志居然占了 28G！\n\n赶紧在 `/etc/docker/daemon.json` 里加上 `log-opts` 限制单文件 50m、最多保留 3 份，清完瞬间清爽。",
				"小内存机器跑服务一定要限制好 MySQL 的 `innodb_buffer_pool_size` 和 Redis 的 `maxmemory`，不然跑着跑着就被 OOM Killer 直接带走。",
			},
		},
		{8, []string{"求助", "问答", "悬赏", "排错", "配置"},
			[]string{
				"【求助】Nginx 反向代理 WebSocket 隔 60 秒就断连，配置怎么改？",
				"【求助】Go 编译出来的二进制在旧版 Linux 上报 GLIBC 版本不够怎么办？",
				"【悬赏求助】MySQL 联合索引顺序怎么建才能同时覆盖 WHERE 和 ORDER BY？",
				"【求助】家里两台路由器想组有线 Mesh，光猫要不要改桥接模式？",
				"【求助】Mac 外接 4K 显示器字体发虚，BetterDisplay 怎么调最舒服？",
				"【求助】Docker Compose 里容器互相访问不通，检查了半天网络配置",
			},
			[]string{
				"如题，自己折腾了一下午查了不少帖子还是没彻底解决，把关键配置和报错现象贴一下：\n\n1. 本地环境测试正常，一上测试服务器就会偶发超时；\n2. 已经确认防火墙端口都放行了。\n\n有遇到过类似坑的大佬麻烦指点一下思路，解决了马上采纳最佳答案！",
				"刚接触这块不太熟，照着文档配完还是有点问题。如果哪位老哥方便给个最小可用配置示例，万分感谢！",
			},
		},
		{9, []string{"摄影", "胶片", "扫街", "富士", "风光"},
			[]string{
				"周末带着老理光 GR 去老城区扫了一下午街，分享几张直出",
				"富士胶片模拟调色参数抄作业：阴天拍街景用 Classic Chrome 真耐看",
				"新手第一台微单，选定焦 35mm 还是 24-70 变焦挂机？",
				"雨夜霓虹拍了一组，大光圈虚化下的城市反光太有感觉了",
				"拍了三年数码，最近买了个二手胶片傻瓜机找回按快门的仪式感",
			},
			[]string{
				"周六下午天色阴沉沉的，本来以为出不了片，结果漫反射光线拍建筑细节和街头人物反而特别柔和。\n\n全程 28mm 定焦盲拍，懒得进 Lightroom 精修，微调了一下对比度和暗角就直接发出来和大家交流下构图。",
				"感觉拍照最重要的还是愿意把相机带出门，以前背全画幅加红圈变焦出门两次就吃灰了，换成口袋机之后反而每周都能拍到不少喜欢的瞬间。",
			},
		},
		{10, []string{"日常", "摸鱼", "咖啡", "职场", "随笔"},
			[]string{
				"周五下午四点半，大家现在都在工位上干嘛呢？",
				"戒掉奶茶改喝自己冲的挂耳黑咖啡一个月，体重居然掉了四斤",
				"三十岁之后越来越觉得，下班后能安静打两把游戏或者逛逛论坛就是幸福",
				"来聊聊你买过最不后悔的一件 200 块以内的小物件",
				"雨天窝在家里听歌看帖子，顺便晒晒我家那只天天睡大觉的橘猫",
				"大家平时几点睡觉？每次说十一点前睡结果刷着刷着就一点了",
			},
			[]string{
				"一周最难熬的就是周五下午这最后两个小时，活儿基本干完了，新需求又不想现在开，泡杯茶上来和各位坛友聊聊天。\n\n顺便问问大家周末有什么安排？打算宅家补觉还是出门转转？",
				"以前总想买各种大件提升幸福感，后来发现真正天天用得上的反而是些几十块钱的小玩意：比如一个顺手的桌面杯垫、一根编织快充线、还有一把不硌手的指甲刀。大家有什么私藏好物欢迎安利！",
			},
		},
		{11, []string{"出闲置", "求购", "数码", "外设", "北京"},
			[]string{
				"【出】自用 95 新 Keychron K2 机械键盘茶轴，箱说全顺丰包邮",
				"【出】换代出闲置联想拯救者 135W 氮化镓充电器，成色极新",
				"【求购】收一块 4T 或 8T 垂直盘放 NAS 里用，要求无坏道通电时间别太长",
				"【出】自用 Kindle Paperwhite 5 8G 墨水屏，带保护壳基本没怎么看",
				"【出】闲置 27 寸 2K 办公显示器，支持 Type-C 一线连，仅限同城自提",
			},
			[]string{
				"个人自用闲置，升级设备换下来的，功能完全正常无拆修，成色看描述大概 9 成新以上。\n\n坛友报暗号直接小刀 20，走正规二手平台担保交易，当天顺丰发出，不接屠龙刀哈。",
				"想收一台成色好点的自用，不急收，有闲置吃灰的老哥可以带价和通电截图私信我。",
			},
		},
		{12, []string{"读书", "电影", "播客", "纪录片", "推荐"},
			[]string{
				"今年读完最惊艳的三本非虚构书单，通勤路上看完全停不下来",
				"重温了一遍《星际穿越》，十年前和现在看完全是不一样的心境",
				"求推荐几档适合写代码或者开车时候听的高质量中文播客",
				"看完一部冷门高分悬疑剧，节奏紧凑不注水，强推给剧荒的朋友",
				"电子书和纸质书大家现在怎么分配？技术书感觉还是纸质好翻查",
			},
			[]string{
				"前阵子刷短视频刷得注意力越来越碎片化，逼着自己每天睡前半小时把手机放客厅，老老实实翻纸质书，坚持了一个月睡眠居然都变好了。\n\n最近刚读完两本历史和人物传记，准备再挑几本轻松点的散文，大家有私藏好书欢迎推荐！",
				"平时上下班通勤单程四十分钟，听播客比听歌更容易消磨时间。目前常听的偏科技和商业访谈多一点，想换换口味听听人文或者生活类的。",
			},
		},
	}

	metas := make([]threadMeta, 0, totalThreads)
	const batchSize = 250
	var b strings.Builder
	args := make([]any, 0, batchSize*18)
	inBatch := 0

	flush := func() {
		if inBatch == 0 {
			return
		}
		q := `INSERT INTO threads (id, board_id, user_id, title, content_md, content_html, tags_json, is_pinned, pinned_until, is_digest, is_locked, views_count, likes_count, replies_count, accepted_reply_id, bounty_coins, bounty_paid, tips_total, last_reply_user_id, last_reply_at, bumped_at, deleted_at, created_at, updated_at) VALUES ` + b.String()
		mustExec(db, q, args...)
		b.Reset()
		args = args[:0]
		inBatch = 0
	}

	extraSuffixes := []string{
		"", "", "", "（实测分享）", "，求老哥给点建议", "，记录一下踩坑过程",
		" - 2026 更新", "，欢迎大家交流", "（附详细对比）", "，纠结好几天了",
	}

	for id := 1; id <= totalThreads; id++ {
		bt := tpls[rng.Intn(len(tpls))]
		// Keep thread #1..#4 as nice pinned/official showcase threads
		if id <= 4 {
			bt = tpls[id-1]
		}
		userID := uint64(1 + rng.Intn(totalUsers))
		if id == 1 {
			userID = 1
		}

		title := bt.titles[rng.Intn(len(bt.titles))]
		if id > 20 {
			title += extraSuffixes[rng.Intn(len(extraSuffixes))]
		}
		if len([]rune(title)) > 110 {
			title = string([]rune(title)[:110])
		}
		bodyMD := bt.bodies[rng.Intn(len(bt.bodies))]
		bodyHTML := simpleMDToHTML(bodyMD)

		// Pick 1..3 tags
		tagCount := 1 + rng.Intn(3)
		if tagCount > len(bt.tags) {
			tagCount = len(bt.tags)
		}
		pickedTags := make([]string, 0, tagCount)
		offset := rng.Intn(len(bt.tags))
		for k := 0; k < tagCount; k++ {
			pickedTags = append(pickedTags, bt.tags[(offset+k)%len(bt.tags)])
		}
		tagsJSON, _ := json.Marshal(pickedTags)

		isPinned := id <= 3
		isDigest := id <= 4 || rng.Intn(100) < 4 // ~4% digest
		isLocked := !isPinned && rng.Intn(200) == 0
		isQA := bt.boardID == 8 || strings.Contains(title, "求助")
		var bountyCoins uint
		if isQA && rng.Intn(100) < 35 {
			bountyOpts := []uint{10, 20, 30, 50, 80, 100}
			bountyCoins = bountyOpts[rng.Intn(len(bountyOpts))]
		}

		// Spread timestamps: ~12% in last 7 days, rest over last 180 days
		var createdAt time.Time
		if id <= 600 {
			createdAt = now.Add(-time.Duration(1+rng.Intn(7*24*60)) * time.Minute)
		} else {
			createdAt = now.Add(-time.Duration(7*24+rng.Intn(173*24)) * time.Hour)
		}

		replyCount := minReplies + rng.Intn(maxReplies-minReplies+1)
		views := uint(replyCount*6 + rng.Intn(400) + 30)
		likes := uint(rng.Intn(replyCount/2 + 8))
		tipsTotal := uint(0)
		if isDigest && rng.Intn(3) == 0 {
			tipsTotal = uint((1 + rng.Intn(4)) * 5)
		}

		ts := createdAt.Format("2006-01-02 15:04:05")
		if inBatch > 0 {
			b.WriteByte(',')
		}
		b.WriteString("(?,?,?,?,?,?,?,?,NULL,?,?,?,?,?,NULL,?,0,?,NULL,NULL,?,NULL,?,?)")
		args = append(args,
			uint64(id), bt.boardID, userID, title, bodyMD, bodyHTML, string(tagsJSON),
			boolToInt(isPinned), boolToInt(isDigest), boolToInt(isLocked),
			views, likes, uint(replyCount), bountyCoins, tipsTotal,
			ts, ts, ts,
		)
		inBatch++
		if inBatch >= batchSize {
			flush()
		}

		metas = append(metas, threadMeta{
			ID:         uint64(id),
			BoardID:    bt.boardID,
			UserID:     userID,
			CreatedAt:  createdAt,
			ReplyCount: replyCount,
			HasBounty:  bountyCoins > 0,
			IsQA:       isQA,
			IsDigest:   isDigest,
		})
	}
	flush()

	// Sync board topics_count
	mustExec(db, `UPDATE boards b SET topics_count = (SELECT COUNT(*) FROM threads t WHERE t.board_id = b.id AND t.deleted_at IS NULL)`)
	return metas
}

func seedRepliesAndSyncThreads(db *sql.DB, rng *rand.Rand, now time.Time, metas []threadMeta) int64 {
	replyPool := []string{
		"同款路过，用了快一年目前一切稳如老狗。",
		"插个眼，正好最近也在看这个，等大佬们解答。",
		"感谢分享，先收藏了周末照着折腾一下。",
		"楼上说得挺中肯，预算够的话建议直接一步到位，省得后面二次花钱。",
		"哈哈哈哈太真实了，简直像在我工位装了监控。",
		"我上个月刚踩过一模一样的坑，改完配置重启一下服务就好了。",
		"这个价格挺香的，海鲜市场蹲好久都没见到这么好成色的。",
		"建议顺便把数据备份做好，折腾硬件最怕一不小心手滑。",
		"路过帮顶，祝楼主早日解决！",
		"亲测有效！刚照着你的步骤试了一遍，耗时直接少了一半。",
		"续航能撑 8 小时已经很满足了，我那台旧本子拔了电两小时就报警。",
		"感觉还是得看个人使用场景，别盲目追新款，适合自己最划算。",
		"马克一下，明天上班摸鱼慢慢看。",
		"我也遇到过类似报错，查日志发现是超时时间设太短了，调大一点就稳了。",
		"不错不错，这色调看着真舒服，请问直出还是后期调过？",
		"同感，年纪大了反而喜欢这种干干净净、没有算法推荐的论坛。",
		"已经点赞支持了，期待后续更新！",
		"稍微补充一点：如果是在 Docker 里跑，记得把时区环境变量加上。",
		"实话实说，32G 内存现在真不算过剩，多开几个容器加浏览器分分钟吃满。",
		"我朋友去年买过同款，品控稍微看运气，到手记得先跑一轮烤机测试。",
		"这价格还要啥自行车，闭眼冲就完了。",
		"前排围观大佬秀操作，学到了不少细节。",
		"刚试了一下你推荐的那个小工具，确实比之前用的顺手太多。",
		"同意，简单稳定比花里胡哨的功能重要得多。",
		"请问楼主这个功耗是用功率计实测的吗？待机 11W 也太省电了。",
		"留名学习，每次逛这个版块都能种草一堆东西哈哈。",
		"我一般习惯每半年清一次灰，散热好了风扇噪音小很多。",
		"可以的，思路很清晰，问题定位得非常准确。",
		"刚好周末有空，准备也搭一套试试看效果。",
		"BD，成色看着不错，帮顶一下祝早出。",
		"确实，以前折腾各种复杂方案，最后发现最朴素的方法最不容易出幺蛾子。",
		"谢谢热心解答！按你说的排查果然找到了原因，已经解决了。",
		"晚上刷到这帖差点又忍不住下单，理智告诉我先忍住……",
		"强烈赞同！暗黑模式千万别用纯黑，深蓝灰看着眼睛舒服多了。",
		"这个书单我读过两本，确实耐看，顺便安利一下作者另一本。",
		"小团队真的别盲目上微服务，单体写好模块边界维护起来爽太多。",
		"同城帮顶，可惜前两天刚买完，不然直接自提了。",
		"连签差一天断了太难受了，还好现在商城有补签卡可以救一下。",
		"刚升级到 LV4 发现换封面半价，赶紧上来换了张新图哈哈。",
		"这帖子干货满满，建议版主给加个精华！",
	}

	mustExec(db, "SET unique_checks = 0")
	mustExec(db, "SET foreign_key_checks = 0")

	const batchSize = 2000
	var b strings.Builder
	args := make([]any, 0, batchSize*10)
	inBatch := 0

	flushReplies := func() {
		if inBatch == 0 {
			return
		}
		q := `INSERT INTO replies (id, thread_id, user_id, floor_num, quote_reply_id, content_md, content_html, likes_count, tips_total, deleted_at, created_at, updated_at) VALUES ` + b.String()
		mustExec(db, q, args...)
		b.Reset()
		args = args[:0]
		inBatch = 0
	}

	type threadPatch struct {
		ThreadID        uint64
		LastReplyUserID uint64
		LastReplyAt     string
		AcceptedReplyID *uint64
		BountyPaid      int
	}
	patches := make([]threadPatch, 0, len(metas))

	var nextReplyID uint64 = 1
	for _, tm := range metas {
		span := now.Sub(tm.CreatedAt)
		if span < time.Minute {
			span = time.Minute
		}
		step := span / time.Duration(tm.ReplyCount+1)
		if step < time.Second {
			step = time.Second
		}

		firstReplyID := nextReplyID
		var lastUID uint64
		var lastTime time.Time
		var acceptedID *uint64

		for i := 0; i < tm.ReplyCount; i++ {
			rid := nextReplyID
			nextReplyID++

			uid := uint64(1 + rng.Intn(totalUsers))
			if i == tm.ReplyCount-1 && uid == tm.UserID {
				uid = (uid % totalUsers) + 1
			}
			floorNum := uint(i + 2)
			var quoteID any = nil
			if i > 1 && rng.Intn(5) == 0 {
				qTarget := firstReplyID + uint64(rng.Intn(i))
				quoteID = qTarget
			}

			txt := replyPool[rng.Intn(len(replyPool))]
			htmlTxt := "<p>" + html.EscapeString(txt) + "</p>"
			likes := uint(0)
			if rng.Intn(4) == 0 {
				likes = uint(1 + rng.Intn(12))
			}

			rTime := tm.CreatedAt.Add(step * time.Duration(i+1))
			if rTime.After(now) {
				rTime = now
			}
			rStr := rTime.Format("2006-01-02 15:04:05")

			if inBatch > 0 {
				b.WriteByte(',')
			}
			b.WriteString("(?,?,?,?,?,?,?,?,0,NULL,?,?)")
			args = append(args, rid, tm.ID, uid, floorNum, quoteID, txt, htmlTxt, likes, rStr, rStr)
			inBatch++
			if inBatch >= batchSize {
				flushReplies()
			}

			lastUID = uid
			lastTime = rTime
			// Mark an accepted best answer for ~75% of Q&A threads (not the author's own reply)
			if tm.IsQA && acceptedID == nil && i >= 1 && uid != tm.UserID && rng.Intn(100) < 75 {
				idCopy := rid
				acceptedID = &idCopy
			}
		}

		bountyPaid := 0
		if tm.HasBounty && acceptedID != nil {
			bountyPaid = 1
		}
		patches = append(patches, threadPatch{
			ThreadID:        tm.ID,
			LastReplyUserID: lastUID,
			LastReplyAt:     lastTime.Format("2006-01-02 15:04:05"),
			AcceptedReplyID: acceptedID,
			BountyPaid:      bountyPaid,
		})
	}
	flushReplies()

	// Batch update threads' last_reply_user_id, last_reply_at, bumped_at, accepted_reply_id, bounty_paid
	tx, err := db.Begin()
	if err != nil {
		log.Fatalf("begin patch tx: %v", err)
	}
	stmt, err := tx.Prepare(`UPDATE threads SET last_reply_user_id = ?, last_reply_at = ?, bumped_at = ?, accepted_reply_id = ?, bounty_paid = ? WHERE id = ?`)
	if err != nil {
		log.Fatalf("prepare patch stmt: %v", err)
	}
	for _, p := range patches {
		var acc any = nil
		if p.AcceptedReplyID != nil {
			acc = *p.AcceptedReplyID
		}
		if _, err := stmt.Exec(p.LastReplyUserID, p.LastReplyAt, p.LastReplyAt, acc, p.BountyPaid, p.ThreadID); err != nil {
			log.Fatalf("patch thread %d: %v", p.ThreadID, err)
		}
	}
	_ = stmt.Close()
	if err := tx.Commit(); err != nil {
		log.Fatalf("commit patch tx: %v", err)
	}

	mustExec(db, "SET unique_checks = 1")
	mustExec(db, "SET foreign_key_checks = 1")
	return int64(nextReplyID - 1)
}

func seedPolls(db *sql.DB, rng *rand.Rand, now time.Time, metas []threadMeta) {
	pollTemplates := []struct {
		title   string
		multi   bool
		options []string
	}{
		{"大家平时主力开发环境用什么系统？", false, []string{"macOS", "Windows + WSL2", "Ubuntu / Debian", "Arch Linux"}},
		{"选一台 14 寸随身生产力本，你最看重哪两点？", true, []string{"续航时间", "键盘手感", "屏幕素质", "接口丰富", "重量轻"}},
		{"你每天逛论坛主要在哪个时间段？", false, []string{"早上通勤", "午休摸鱼", "晚上下班后", "深夜睡前"}},
		{"家庭存储方案目前你在用哪一种？", false, []string{"群晖 / 威联通成品 NAS", "自组飞牛 / TrueNAS", "移动硬盘手动备份", "纯云盘"}},
	}

	var pollID uint64 = 1
	var optID uint64 = 1
	for i := 0; i < 80 && i*50+5 < len(metas); i++ {
		tm := metas[i*50+5]
		pt := pollTemplates[i%len(pollTemplates)]
		exp := now.AddDate(0, 1, 0).Format("2006-01-02 15:04:05")
		ts := tm.CreatedAt.Format("2006-01-02 15:04:05")
		mustExec(db, `INSERT INTO polls (id, thread_id, title, is_multiple, total_voters, expires_at, created_at) VALUES (?, ?, ?, ?, 0, ?, ?)`,
			pollID, tm.ID, pt.title, boolToInt(pt.multi), exp, ts)

		optIDs := make([]uint64, len(pt.options))
		counts := make([]int, len(pt.options))
		for oi, label := range pt.options {
			optIDs[oi] = optID
			mustExec(db, `INSERT INTO poll_options (id, poll_id, label, votes_count, sort_order, created_at) VALUES (?, ?, ?, 0, ?, ?)`,
				optID, pollID, label, oi+1, ts)
			optID++
		}

		// Cast 15..35 random votes
		voters := 15 + rng.Intn(20)
		used := make(map[uint64]bool, voters)
		for v := 0; v < voters; v++ {
			uid := uint64(1 + rng.Intn(totalUsers))
			if used[uid] {
				continue
			}
			used[uid] = true
			pick := rng.Intn(len(optIDs))
			counts[pick]++
			mustExec(db, `INSERT IGNORE INTO poll_votes (poll_id, option_id, user_id, created_at) VALUES (?, ?, ?, ?)`,
				pollID, optIDs[pick], uid, ts)
		}
		for oi, oid := range optIDs {
			mustExec(db, `UPDATE poll_options SET votes_count = ? WHERE id = ?`, counts[oi], oid)
		}
		mustExec(db, `UPDATE polls SET total_voters = ? WHERE id = ?`, len(used), pollID)
		pollID++
	}
}

func seedSocialAndHonor(db *sql.DB, rng *rand.Rand, now time.Time, metas []threadMeta, joinTimes []time.Time) {
	ts := now.Format("2006-01-02 15:04:05")

	// User medals: admin gets all 6, plus ~800 random users get 1..2 medals
	for m := 1; m <= 6; m++ {
		mustExec(db, `INSERT IGNORE INTO user_medals (user_id, medal_id, created_at) VALUES (1, ?, ?)`, m, ts)
	}
	var mb strings.Builder
	mArgs := make([]any, 0, 2400)
	for i := 0; i < 800; i++ {
		uid := uint64(2 + rng.Intn(totalUsers-1))
		mid := uint64(1 + rng.Intn(6))
		if i > 0 {
			mb.WriteByte(',')
		}
		mb.WriteString("(?,?,?)")
		mArgs = append(mArgs, uid, mid, ts)
	}
	mustExec(db, `INSERT IGNORE INTO user_medals (user_id, medal_id, created_at) VALUES `+mb.String(), mArgs...)
	mustExec(db, `UPDATE users u JOIN (SELECT user_id, MIN(medal_id) AS mid FROM user_medals GROUP BY user_id) um ON u.id = um.user_id SET u.equipped_medal_id = um.mid WHERE u.id > 1`)

	// User achievements: founder for 1..100, plus first_post / digest_writer / reputation_250
	var ab strings.Builder
	aArgs := make([]any, 0, 1000)
	aCount := 0
	flushAch := func() {
		if aCount == 0 {
			return
		}
		mustExec(db, `INSERT IGNORE INTO user_achievements (user_id, code, unlocked_at) VALUES `+ab.String(), aArgs...)
		ab.Reset()
		aArgs = aArgs[:0]
		aCount = 0
	}
	addAch := func(uid uint64, code string, t time.Time) {
		if aCount > 0 {
			ab.WriteByte(',')
		}
		ab.WriteString("(?,?,?)")
		aArgs = append(aArgs, uid, code, t.Format("2006-01-02 15:04:05"))
		aCount++
		if aCount >= 500 {
			flushAch()
		}
	}
	for uid := uint64(1); uid <= 100; uid++ {
		addAch(uid, "founder", joinTimes[uid])
	}
	addAch(1, "first_post", joinTimes[1])
	addAch(1, "digest_writer", now.AddDate(0, -2, 0))
	addAch(1, "reputation_250", now.AddDate(0, -3, 0))
	addAch(1, "streak_7", now.AddDate(0, -1, 0))
	addAch(1, "social_star", now.AddDate(0, -1, 0))

	seenFirstPost := make(map[uint64]bool)
	for _, tm := range metas {
		if !seenFirstPost[tm.UserID] {
			seenFirstPost[tm.UserID] = true
			addAch(tm.UserID, "first_post", tm.CreatedAt)
		}
		if tm.IsDigest {
			addAch(tm.UserID, "digest_writer", tm.CreatedAt)
		}
	}
	flushAch()

	// Pin thread #1 for admin, and pin one thread for ~150 active authors
	mustExec(db, `UPDATE users SET pinned_thread_id = 1 WHERE id = 1`)
	pinnedDone := map[uint64]bool{1: true}
	for _, tm := range metas {
		if len(pinnedDone) >= 150 {
			break
		}
		if !pinnedDone[tm.UserID] && (tm.IsDigest || rng.Intn(20) == 0) {
			pinnedDone[tm.UserID] = true
			mustExec(db, `UPDATE users SET pinned_thread_id = ? WHERE id = ?`, tm.ID, tm.UserID)
		}
	}

	// Thread likes (~20,000), bookmarks (~3,000), user_follows (~4,000), board_follows (~3,000)
	insertPairs(db, "thread_likes", "user_id, thread_id, created_at", 20000, rng, now, totalUsers, totalThreads)
	insertPairs(db, "bookmarks", "user_id, thread_id, created_at", 3000, rng, now, totalUsers, totalThreads)
	insertPairs(db, "board_follows", "user_id, board_id, created_at", 3000, rng, now, totalUsers, 12)

	// User follows (avoid self-follow, give admin 60+ followers)
	var fb strings.Builder
	fArgs := make([]any, 0, 1500)
	fc := 0
	flushFollow := func() {
		if fc == 0 {
			return
		}
		mustExec(db, `INSERT IGNORE INTO user_follows (follower_id, followee_id, created_at) VALUES `+fb.String(), fArgs...)
		fb.Reset()
		fArgs = fArgs[:0]
		fc = 0
	}
	for u := uint64(2); u <= 80; u++ {
		if fc > 0 {
			fb.WriteByte(',')
		}
		fb.WriteString("(?,1,?)")
		fArgs = append(fArgs, u, ts)
		fc++
	}
	for i := 0; i < 4000; i++ {
		a := uint64(1 + rng.Intn(totalUsers))
		b := uint64(1 + rng.Intn(totalUsers))
		if a == b {
			continue
		}
		if fc > 0 {
			fb.WriteByte(',')
		}
		fb.WriteString("(?,?,?)")
		fArgs = append(fArgs, a, b, now.Add(-time.Duration(rng.Intn(180*24))*time.Hour).Format("2006-01-02 15:04:05"))
		fc++
		if fc >= 500 {
			flushFollow()
		}
	}
	flushFollow()
}

func insertPairs(db *sql.DB, table, cols string, count int, rng *rand.Rand, now time.Time, maxA, maxB int) {
	var b strings.Builder
	args := make([]any, 0, 1500)
	n := 0
	flush := func() {
		if n == 0 {
			return
		}
		mustExec(db, fmt.Sprintf("INSERT IGNORE INTO %s (%s) VALUES %s", table, cols, b.String()), args...)
		b.Reset()
		args = args[:0]
		n = 0
	}
	for i := 0; i < count; i++ {
		a := uint64(1 + rng.Intn(maxA))
		v := uint64(1 + rng.Intn(maxB))
		t := now.Add(-time.Duration(rng.Intn(120*24)) * time.Hour).Format("2006-01-02 15:04:05")
		if n > 0 {
			b.WriteByte(',')
		}
		b.WriteString("(?,?,?)")
		args = append(args, a, v, t)
		n++
		if n >= 500 {
			flush()
		}
	}
	flush()
}

func seedActivityAndOps(db *sql.DB, rng *rand.Rand, now time.Time, metas []threadMeta) {
	ts := now.Format("2006-01-02 15:04:05")

	// Coin logs: give admin rich check-in logs over past 160 days (for heatmap!) + 10,000 community logs
	var cb strings.Builder
	cArgs := make([]any, 0, 3000)
	cc := 0
	flushCoins := func() {
		if cc == 0 {
			return
		}
		mustExec(db, `INSERT INTO coin_logs (user_id, delta, balance_after, biz_type, biz_id, reason, created_at) VALUES `+cb.String(), cArgs...)
		cb.Reset()
		cArgs = cArgs[:0]
		cc = 0
	}
	addCoin := func(uid uint64, delta int, bal uint, biz, reason string, t time.Time) {
		if cc > 0 {
			cb.WriteByte(',')
		}
		cb.WriteString("(?,?,?,?,NULL,?,?)")
		cArgs = append(cArgs, uid, delta, bal, biz, reason, t.Format("2006-01-02 15:04:05"))
		cc++
		if cc >= 500 {
			flushCoins()
		}
	}
	for d := 0; d < 160; d++ {
		if rng.Intn(10) < 7 {
			addCoin(1, 13, 9999, "checkin", "每日签到奖励（含 LV8 等级加成 +8 币）", now.AddDate(0, 0, -d))
		}
	}
	for i := 0; i < 8000; i++ {
		uid := uint64(1 + rng.Intn(totalUsers))
		t := now.Add(-time.Duration(rng.Intn(150*24)) * time.Hour)
		if rng.Intn(2) == 0 {
			addCoin(uid, 5, uint(100+rng.Intn(400)), "checkin", "每日签到奖励", t)
		} else {
			addCoin(uid, 10, uint(100+rng.Intn(400)), "post", "发表新主题奖励", t)
		}
	}
	flushCoins()

	// System announcements
	mustExec(db, `INSERT INTO system_announcements (title, content, link, sender_id, sender_name, is_active, created_at) VALUES
		('KuBBS 酷坛 2.0 新版上线：个人封面、等级权益与排行榜', '欢迎大家体验全新个人主页封面、LV1~LV8 等级折扣与每日签到补签卡功能！\n如有任何建议请前往站务版块反馈。', '/leaderboard', 1, 'admin', 1, ?),
		('社区内容规范提醒', '发帖提问请尽量提供完整环境信息，二手交易请走正规担保渠道，共同维护友善纯粹的讨论氛围。', '/b/announce', 1, 'admin', 1, ?)`,
		now.AddDate(0, 0, -2).Format("2006-01-02 15:04:05"),
		now.AddDate(0, 0, -10).Format("2006-01-02 15:04:05"))

	// Sample notifications & direct messages for admin
	for i := 2; i <= 12; i++ {
		mustExec(db, `INSERT INTO notifications (user_id, actor_id, type, title, content, link, is_read, created_at) VALUES
			(1, ?, 'reply', ?, '', ?, ?, ?)`,
			uint64(i), fmt.Sprintf("坛友回复了你的主题 #%d", (i%4)+1), fmt.Sprintf("/t/%d", (i%4)+1), boolToInt(i > 6),
			now.Add(-time.Duration(i*3)*time.Hour).Format("2006-01-02 15:04:05"))
	}
	mustExec(db, `INSERT INTO direct_messages (conv_key, sender_id, receiver_id, content, is_read, created_at) VALUES
		('1:2', 2, 1, '站长你好，新版个人封面和热力图效果很棒！', 0, ?),
		('1:3', 3, 1, '请问二手区发帖有没有等级要求呀？', 1, ?),
		('1:3', 1, 3, '注册满正常状态即可发帖，交易记得走正规担保平台哦。', 1, ?)`,
		now.Add(-2*time.Hour).Format("2006-01-02 15:04:05"),
		now.Add(-8*time.Hour).Format("2006-01-02 15:04:05"),
		now.Add(-7*time.Hour).Format("2006-01-02 15:04:05"))

	// Invite codes
	for i := 1; i <= 12; i++ {
		mustExec(db, `INSERT INTO invite_codes (code, creator_id, used_by, used_at, created_at) VALUES (?, 1, NULL, NULL, ?)`,
			fmt.Sprintf("KUBBS-2026-%04d", 1000+i), ts)
	}

	// Sample reports (5 pending, 5 handled)
	reasons := []string{"广告推广", "灌水无意义", "言语不当", "分类错误", "重复发帖"}
	for i := 0; i < 10; i++ {
		status := 0
		var handler any = nil
		var handledAt any = nil
		note := ""
		if i >= 5 {
			status = 2
			handler = uint64(1)
			handledAt = ts
			note = "经核查未发现明显违规"
		}
		mustExec(db, `INSERT INTO reports (reporter_id, target_type, target_id, reason, detail, status, handler_id, handle_note, created_at, handled_at)
			VALUES (?, 'thread', ?, ?, '请版主帮忙核查一下这篇内容', ?, ?, ?, ?, ?)`,
			uint64(10+i), metas[100+i].ID, reasons[i%len(reasons)], status, handler, note,
			now.Add(-time.Duration((i+1)*5)*time.Hour).Format("2006-01-02 15:04:05"), handledAt)
	}

	// Audit log
	mustExec(db, `INSERT INTO audit_logs (operator_id, operator_name, permission_code, action, target_type, target_id, detail, ip, created_at) VALUES
		(1, 'admin', 'admin.ads.manage', 'system.seed', 'site', NULL, '初始化社区全量演示数据（5000 用户 / 5000 主题）', '127.0.0.1', ?)`, ts)
}

func seedRedisCheckins(ctx context.Context, rdb *redis.Client, rng *rand.Rand, now time.Time) {
	for d := 0; d < 10; d++ {
		day := now.AddDate(0, 0, -d)
		key := "kubbs:checkin:" + day.Format("20060102")
		pipe := rdb.Pipeline()
		// Give admin a 4-day streak (skip day 2 so retro check-in can also be tested!)
		if d != 2 && d < 6 {
			pipe.SetBit(ctx, key, 1, 1)
		}
		dailyUsers := 180 + rng.Intn(160)
		for i := 0; i < dailyUsers; i++ {
			uid := int64(2 + rng.Intn(totalUsers-1))
			pipe.SetBit(ctx, key, uid, 1)
		}
		pipe.Expire(ctx, key, 45*24*time.Hour)
		_, _ = pipe.Exec(ctx)
	}
}

func simpleMDToHTML(md string) string {
	paras := strings.Split(strings.TrimSpace(md), "\n\n")
	var b strings.Builder
	for _, p := range paras {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		escaped := html.EscapeString(p)
		escaped = strings.ReplaceAll(escaped, "\n", "<br>")
		b.WriteString("<p>")
		b.WriteString(escaped)
		b.WriteString("</p>")
	}
	return b.String()
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
