# KuBBS v2.0

<p align="center">
  <strong>轻量、现代、开箱即用的 Go 全栈中文社区论坛系统</strong>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.23+-00ADD8?logo=go&logoColor=white" alt="Go 1.23+">
  <img src="https://img.shields.io/badge/Gin-1.10-008ECF" alt="Gin">
  <img src="https://img.shields.io/badge/MySQL-8.0+-4479A1?logo=mysql&logoColor=white" alt="MySQL 8.0+">
  <img src="https://img.shields.io/badge/Redis-7-DC382D?logo=redis&logoColor=white" alt="Redis 7">
  <img src="https://img.shields.io/badge/Bootstrap-5.3.9-7952B3?logo=bootstrap&logoColor=white" alt="Bootstrap 5.3.9">
</p>

**KuBBS v2.0** 是一款基于 **Go (Gin + GORM) + MySQL 8.0 + Redis 7 + Go SSR (`html/template`) + Bootstrap 5 + 原生 JS** 构建的通用中文社区论坛系统。拒绝重前端构建负担，坚持服务端直出（SEO 友好、首屏极速），同时提供完整的社区互动、成长激励、积分商城与精细化 RBAC 管理后台。

---

## 核心特性

### 1. 社区内容与互动
- **动态版块与分类**：支持自定义版块分类、首页顶部 Tab 展示控制、版块关注、置顶/精华/热门筛选与全文检索。
- **富文本 Markdown 创作**：
  - 统一图标化 Markdown 工具栏（发帖与回复复用同一组件，支持 `Ctrl/⌘+B`、`Ctrl/⌘+I` 快捷键）。
  - 支持后台动态配置**发帖参考模板**（提问求助、教程分享、评测体验、作品展示、闲置交流等）。
  - 支持 GFM 语法、实时预览、`@用户名` 自动高亮与通知提醒、表情插入、图片拖拽/粘贴上传、本地草稿自动暂存。
  - 代码块内置定制双模式语法高亮（浅色宣纸青瓷 / 深色墨玉清辉）与一键复制；回复内图片固定尺寸展示并支持灯箱放大。
- **问答悬赏与社区投票**：支持发帖托管铜币悬赏、采纳最佳答案自动结算赏金；支持单选/多选社区投票。
- **消息中心与站内私信**：覆盖回复、提及、点赞、打赏、关注与系统广播公告（读扩散），内置实时会话列表与私信功能。

### 2. 成长体系与铜币经济
- **LV1 ~ LV8 等级与特权**：基于社区威望自动成长（含每日威望上限与精华/最佳答案高价值奖励），后台可动态配置等级称号、门槛、配色、自定义头像/封面折扣及签到加币特权；LV6+ 自动解锁高阶头像框。
- **签到、补签与每日任务**：Redis Bitmap 驱动每日签到、连续 7 天奖励、月度签到日历、补签卡（支持近 3 天漏签补签）与每日社区任务。
- **铜币积分商城 (`/shop`)**：支持兑换并佩戴社区勋章、主题置顶卡、自定义头衔卡、社区注册邀请码与签到补签卡；支持对优质主题/回复打赏铜币。
- **荣誉排行榜与成就墙**：提供全站威望榜、本周活跃榜（Top 3 专属王冠标识）与最佳答主榜，8 项社区行为自动解锁荣誉成就并支持佩戴。

### 3. 个人主页与独立资产/设置中心
- **纯净个人主页 (`/u/:username`)**：聚焦公开身份展示——自定义封面（内置 9 款高清封面 + 自定义上传与纵轴裁切）、成员编号 `No.ID`、代表作置顶、近半年活跃热力图、荣誉成就墙与公开主题/回复产出。
- **独立页面收敛**：
  - **账号设置 (`/settings`)**：左栏实时身份名片预览 + 分区导航，右栏分节管理基本资料、8 款内置插画头像、自定义头像/封面与登录密码。
  - **铜币明细 (`/coins`)**：资产收支 4 宫格概览 + 全部/收入/支出筛选流水账本。
  - **我的收藏 (`/bookmarks`)**：独立收藏夹与分页浏览。

### 4. 精细化 RBAC 管理后台 (`/admin`)
- **五分组侧边栏**：概览、内容管理、用户与成长、运营推广、系统与安全。
- **全功能运营工具**：数据概览与趋势、版块与分类管理、主题治理、举报审核、回收站恢复/彻底删除、发帖模板动态管理、用户状态/铜币/角色管理、等级与权益配置、积分商城（勋章与道具弹框管理）、广告位、全站/定向系统消息推送、友情链接、站点基础与 SEO/品牌图标设置、安全风控（注册开关、邀请码门槛、敏感词拦截/替换）、RBAC 权限节点配置与全量操作审计日志。

### 5. 主题与视觉体验
- 原生支持 **浅色 / 深色模式** 无缝切换。
- 后台内置 **4 套可切换站点配色方案**（温润青瓷、现代湛蓝、典雅靛蓝、经典石板）与 6 款默认品牌 SVG 图标，支持自定义上传 Logo 与 Favicon。

---

## 技术栈

| 层级 | 技术选型 |
| --- | --- |
| 后端框架 | Go 1.23+, Gin 1.10, GORM 1.25 |
| 数据存储 | MySQL 8.0+ (InnoDB, `utf8mb4`), Redis 7 (`go-redis/v9`) |
| 模板与渲染 | Go `html/template` (SSR 预加载), Goldmark (GFM), Bluemonday (XSS 消毒) |
| 前端样式与交互 | Bootstrap 5.3.9, Bootstrap Icons 1.11, Highlight.js 11.10, 原生 ES6 JS |
| 部署与容器化 | Docker 多阶段构建, Docker Compose (内置 MySQL/Redis 健康检查) |

---

## 目录结构

```text
.
├── cmd/
│   ├── server/main.go           # 服务启动入口
│   └── seed/main.go             # 大规模仿真演示数据生成工具（可选）
├── configs/
│   └── config.yaml              # 默认运行配置（支持 KUBBS_* 环境变量覆盖）
├── internal/
│   ├── app/                     # 依赖装配、后台定时任务与优雅停机
│   ├── config/                  # Viper 配置加载
│   ├── database/                # MySQL 与 Redis 连接池初始化
│   ├── handler/
│   │   ├── response.go          # 统一 JSON 响应封装
│   │   ├── upload.go            # 统一图片校验与落盘工具
│   │   ├── page/                # 前台 SSR 页面处理器（forum/profile/community）
│   │   ├── api/                 # 前台 JSON API 处理器（auth/forum/engagement/profile/social）
│   │   └── admin/               # 管理后台 SSR + API 处理器（user/content/growth/operation/settings）
│   ├── middleware/              # RequestID、访问日志、主题、Session、CSRF、限流、RBAC 守卫
│   ├── model/                   # 数据表模型、等级/成就/图标元数据定义
│   ├── renderer/                # Go 模板预加载、分页窗口函数与辅助方法
│   ├── router/                  # 模块化路由注册（router/page/api/admin）
│   └── service/                 # 核心业务服务层（论坛、认证、铜币、互动、社交、站点、RBAC、后台）
├── web/
│   ├── static/                  # CSS、JS、内置头像/封面/站点图标、上传目录
│   └── templates/               # layouts / partials / front / admin 模板
├── schema.sql                   # 完整建表语句与通用基础初始化数据
├── Dockerfile
└── docker-compose.yml
```

---

## 快速开始

### 方式一：Docker Compose 一键部署（推荐）

```bash
git clone https://github.com/hhandhuan/ku-bbs.git
cd ku-bbs
docker compose up -d --build
```

启动完成后访问：
- 社区首页：`http://localhost:8080`
- 健康检查：`http://localhost:8080/healthz`

> 首次启动时 MySQL 会自动导入 `schema.sql`（约需 20~30 秒），`kubbs-app` 已配置 `service_healthy` 依赖，会自动等待 MySQL 与 Redis 就绪后启动。

### 方式二：本地源码运行

**环境要求**：Go `1.23+`、MySQL `8.0+`、Redis `7+`

1. **初始化数据库**

```bash
mysql -u root -p < schema.sql
```

2. **修改配置**

编辑 [`configs/config.yaml`](configs/config.yaml)，确认 `mysql.dsn` 与 `redis.addr` 指向你的本地实例（数据库默认名可为 `kubbs` 或 `kubbsv2`）。

3. **启动服务**

```bash
go run ./cmd/server -config configs/config.yaml
```

4. **（可选）写入演示测试数据**

如需体验大量真实感数据（用户、主题、回复、投票、成就与默认超级管理员账号），可运行内置数据填充工具：

```bash
go run ./cmd/seed -config configs/config.yaml
```

> ⚠️ **注意**：`cmd/seed` 会清空目标数据库中的业务表并重新生成测试数据，**仅限本地开发或演示环境使用**。执行后默认管理员账号为 `admin` / `admin123`。

---

## 配置说明

支持通过 `configs/config.yaml` 或 `KUBBS_` 前缀环境变量覆盖（`.` 替换为 `_`）：

| 配置项 | 环境变量 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `server.addr` | `KUBBS_SERVER_ADDR` | `:8080` | HTTP 监听地址 |
| `server.mode` | `KUBBS_SERVER_MODE` | `debug` | 运行模式（`debug` / `release`） |
| `server.site_name` | `KUBBS_SERVER_SITE_NAME` | `KuBBS 社区` | 站点默认名称（后台可动态修改） |
| `mysql.dsn` | `KUBBS_MYSQL_DSN` | 见 `config.yaml` | MySQL 连接串 |
| `redis.addr` | `KUBBS_REDIS_ADDR` | `127.0.0.1:6379` | Redis 地址 |
| `redis.password` | `KUBBS_REDIS_PASSWORD` | `""` | Redis 密码 |
| `session.ttl_hours` | `KUBBS_SESSION_TTL_HOURS` | `168` | 会话有效期（小时） |
| `session.secure_cookie` | `KUBBS_SESSION_SECURE_COOKIE` | `false` | HTTPS 部署建议开启 `true` |

---

## 开发与测试

```bash
# 编译全部包
go build ./...

# 运行单元测试（含模板预加载与核心服务测试）
go test ./...

# 静态代码检查
go vet ./...
```

---

## 安全设计要点

- **XSS 防护**：Markdown 经 Goldmark 渲染后强制经过 Bluemonday 严格白名单消毒，SVG 上传额外拦截脚本与事件属性。
- **CSRF 防护**：全站状态变更请求采用双提交 Cookie + `X-CSRF-Token` 校验。
- **频率限制**：注册、登录、验证码、发帖、回复、举报及图片上传均接入 Redis 滑动限流。
- **资产一致性**：铜币余额采用无符号整型 + 数据库事务原子扣减与流水记账，杜绝并发超扣。
- **权限审计**：后台所有页面与写操作接口均受细粒度 RBAC 权限节点守卫，并完整落盘审计日志。

---

## License

MIT License
