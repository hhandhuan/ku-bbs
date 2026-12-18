# KuBBS

一个基于 Go (Gin + GORM)、MySQL 8、Redis 7 与服务端渲染（`html/template` + Bootstrap 5）实现的中文社区论坛系统。

![KuBBS 产品预览](docs/preview.png)

## 功能概览

- **内容与讨论**：动态版块与分类、分版块版主任命与帖内快捷版务（置顶/加精/锁定/移动版块/删帖/删楼）、置顶/精华/热门筛选、全文检索、Markdown 发帖与回复（支持 GFM、实时预览、快捷格式工具栏、剪贴板粘贴截图与拖拽传图、`@用户名` 自动补全、动态发帖模板、代码高亮、草稿暂存）、「回复可见 (`:::reply`)」与「酷币付费解锁 (`:::coin=N`)」隐藏内容块、问答悬赏与最佳答案采纳、社区投票。
- **成长与酷币**：LV1~LV8 等级与权益折扣、每日签到与连签加成、主题与回复打赏、付费解锁内容（酷币全额转给作者）、排行榜与社区成就。
- **用户与消息**：个人主页（自定义封面、代表作置顶、活跃热力图、社区成就）、账号设置 (`/settings`)、酷币明细 (`/coins`)、我的收藏 (`/bookmarks`)、通知中心与站内私信。
- **后台管理 (`/admin`)**：基于 RBAC 权限节点与审计日志，涵盖数据概览、版块与版主/分类管理、主题审核、举报处理、回收站、发帖模板、用户管理（禁言/封禁即时踢下线、重置密码、调币、角色分配）、等级权益、社区成就、广告位、系统消息推送、友情链接、站点设置及安全风控（注册开关、图形验证码、敏感词过滤）。
- **外观**：支持浅色/深色模式切换，内置 6 套护眼阅读配色主题（暖纸青绿、现代晴蓝、陶土琥珀、竹影护眼、羊皮书卷、烟岚雾蓝）。

## 环境要求

- Go 1.23+
- MySQL 8.0+
- Redis 7+

## 快速启动

### Docker Compose

```bash
git clone https://github.com/hhandhuan/ku-bbs.git
cd ku-bbs
docker compose up -d --build
```

启动后访问 `http://localhost:8080`，健康检查接口为 `/healthz`。首次启动时 MySQL 会自动导入 `schema.sql`。

### 本地运行

1. 导入数据库结构与基础数据：

```bash
mysql -u root -p < schema.sql
```

2. 按需修改 `configs/config.yaml` 中的 MySQL 与 Redis 连接信息。

3. 启动服务：

```bash
go run ./cmd/server -config configs/config.yaml
```

### 默认管理员账号

导入 `schema.sql` 后会自动初始化一个超级管理员账号（首次登录后建议在 `/settings` 修改密码）：

- 用户名：`admin`
- 密码：`admin123pass`

## 配置说明

默认读取 `configs/config.yaml`，所有配置项均支持 `KUBBS_` 前缀环境变量覆盖（层级用 `_` 分隔）：

- `KUBBS_SERVER_ADDR`：监听地址，默认 `:8080`
- `KUBBS_SERVER_MODE`：运行模式，`debug` 或 `release`
- `KUBBS_SERVER_LOG_LEVEL`：日志级别（`debug` / `info` / `warn` / `error`，留空随 `mode` 自动切换）
- `KUBBS_SERVER_TRUSTED_PROXIES`：受信任反向代理 IP/CIDR 列表，默认仅信任本机回环（`127.0.0.1`、`::1`）
- `KUBBS_MYSQL_DSN`：MySQL 连接串
- `KUBBS_REDIS_ADDR` / `KUBBS_REDIS_PASSWORD`：Redis 地址与密码
- `KUBBS_SESSION_TTL_HOURS`：登录会话有效时长（小时），默认 `168`
- `KUBBS_SESSION_SECURE_COOKIE`：HTTPS 部署建议设为 `true`
- `KUBBS_UPLOAD_DIR` / `KUBBS_UPLOAD_MAX_*`：上传根目录及帖子图片、头像、封面、站点图标体积上限
- `rate_limit.*`（如 `KUBBS_RATE_LIMIT_POST_MAX`）：验证码、注册、登录、发帖、回复、上传、举报等接口限流窗口与次数

> 社区运营类参数（新成员初始酷币/威望、默认简介/签名、发帖/回复/签到/加精/采纳奖励、每日威望上限、热门筛选阈值等）无需改配置文件重启，登录管理后台 `/admin/settings` 即可实时调整并全站热生效。
>
> **版主与内容审核配合说明**：在「后台 → 版块与分类」中指派的**分版块版主**可在所辖版块的前台帖子内直接执行置顶、加精、锁定、移版、删帖与删楼；若需要版主同时处理全站用户举报队列（`/admin/reports`）与内容回收站，请在「后台 → 用户与角色」中为其额外分配拥有 `admin.threads.manage` 权限的后台角色。

## 目录结构

```text
cmd/server/           服务入口
configs/              配置文件
internal/
  app/                依赖装配、后台定时任务与优雅停机
  config/             配置加载
  database/           MySQL 与 Redis 初始化
  handler/            HTTP 处理器（page / api / admin + 公共响应与上传）
  middleware/         日志、Session、CSRF、限流、RBAC 权限校验
  model/              数据模型与静态配置
  renderer/           模板预加载与模板函数
  router/             路由注册（page / api / admin）
  service/            业务逻辑层
web/
  static/             静态资源（前后台按需分离的 CSS/JS、默认头像/封面/图标）
  templates/          页面与后台模板
schema.sql            数据库建表与基础初始化脚本
```

## 测试与检查

```bash
go build ./...
go test ./...
go vet ./...
```

## 交流与联系

如有使用问题、功能建议或合作交流，欢迎通过以下方式联系：

- **作者 QQ**：`915664508`（添加请备注 `ku-bbs`）
- **QQ 交流群**：`546408084`

## License

MIT
