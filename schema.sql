-- =============================================================================
-- KuBBS v2.0 完整数据库建表脚本 (MySQL 8.0+)
-- 字符集: utf8mb4 / utf8mb4_0900_ai_ci
-- 存储引擎: InnoDB
-- =============================================================================

CREATE DATABASE IF NOT EXISTS `kubbs`
  DEFAULT CHARACTER SET utf8mb4
  DEFAULT COLLATE utf8mb4_0900_ai_ci;

USE `kubbs`;

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

-- -----------------------------------------------------------------------------
-- 1. 用户表 (users)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `users` (
  `id`                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '用户ID',
  `username`          VARCHAR(32)     NOT NULL COMMENT '用户名（唯一）',
  `email`             VARCHAR(128)    NOT NULL COMMENT '邮箱（唯一）',
  `password_hash`     VARCHAR(255)    NOT NULL COMMENT 'bcrypt 密码哈希',
  `avatar`            VARCHAR(128)    NOT NULL DEFAULT '' COMMENT '头像路径（默认内置8款或自定义上传）',
  `cover`             VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '个人主页封面路径（默认内置9款或自定义上传）',
  `cover_pos_y`       TINYINT UNSIGNED NOT NULL DEFAULT 50 COMMENT '封面垂直取景位置（0~100）',
  `role_title`        VARCHAR(32)     NOT NULL DEFAULT '注册会员' COMMENT '展示头衔（支持自定义头衔卡修改）',
  `is_admin`          TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否管理员：0否 1是',
  `bio`               VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '个人简介',
  `signature`         VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '帖子底部个性签名',
  `coins`             INT UNSIGNED    NOT NULL DEFAULT 80 COMMENT '铜币余额（无符号防负）',
  `reputation`        INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '社区威望',
  `equipped_achievement` VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '当前佩戴荣誉成就编码',
  `pinned_thread_id`  BIGINT UNSIGNED DEFAULT NULL COMMENT '个人主页置顶代表作主题ID',
  `status`            TINYINT         NOT NULL DEFAULT 1 COMMENT '账号状态：1正常 2禁言 3封禁',
  `last_login_at`     DATETIME        DEFAULT NULL COMMENT '最后登录时间',
  `created_at`        DATETIME        NOT NULL COMMENT '注册时间',
  `updated_at`        DATETIME        NOT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_users_username` (`username`),
  UNIQUE KEY `uk_users_email` (`email`),
  KEY `idx_users_reputation` (`reputation` DESC),
  KEY `idx_users_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户表';

-- -----------------------------------------------------------------------------
-- 2. 版块表 (boards)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `boards` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '版块ID',
  `slug`         VARCHAR(64)     NOT NULL COMMENT 'URL 唯一标识，如 tech-dev',
  `group_name`   VARCHAR(64)     NOT NULL COMMENT '所属分区名称',
  `category`     VARCHAR(32)     NOT NULL COMMENT '主分类标识：official/tech/share/life',
  `name`         VARCHAR(64)     NOT NULL COMMENT '版块名称',
  `description`  VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '版块简介',
  `notice`       VARCHAR(500)    NOT NULL DEFAULT '' COMMENT '版块公告',
  `icon`         VARCHAR(64)     NOT NULL DEFAULT 'bi-chat-square-text' COMMENT 'Bootstrap Icons 类名',
  `tone`         VARCHAR(32)     NOT NULL DEFAULT 'node-blue' COMMENT '图标配色类名',
  `sort_order`   INT             NOT NULL DEFAULT 100 COMMENT '排序值（越小越靠前）',
  `topics_count`   INT UNSIGNED      NOT NULL DEFAULT 0 COMMENT '累计主题数',
  `is_hidden`      TINYINT(1)        NOT NULL DEFAULT 0 COMMENT '是否隐藏：0否 1是',
  `post_perm`      VARCHAR(16)       NOT NULL DEFAULT 'all' COMMENT '发帖身份范围：all/staff_only/closed',
  `min_post_level` TINYINT UNSIGNED  NOT NULL DEFAULT 1 COMMENT '发帖最低等级要求（1~8）',
  `min_post_days`  SMALLINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '发帖最低注册天数要求（0~365）',
  `allow_reply`    TINYINT(1)        NOT NULL DEFAULT 1 COMMENT '是否允许普通会员回帖：0否 1是',
  `created_at`     DATETIME          NOT NULL,
  `updated_at`   DATETIME        NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_boards_slug` (`slug`),
  KEY `idx_boards_category_sort` (`category`, `sort_order`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='社区版块表';

-- -----------------------------------------------------------------------------
-- 3. 版块版主关联表 (board_moderators)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `board_moderators` (
  `board_id`   BIGINT UNSIGNED NOT NULL COMMENT '版块ID',
  `user_id`    BIGINT UNSIGNED NOT NULL COMMENT '版主用户ID',
  `created_at` DATETIME        NOT NULL,
  PRIMARY KEY (`board_id`, `user_id`),
  KEY `idx_board_mods_user` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='版块版主关联表';

-- -----------------------------------------------------------------------------
-- 4. 用户关注版块表 (board_follows)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `board_follows` (
  `user_id`    BIGINT UNSIGNED NOT NULL COMMENT '用户ID',
  `board_id`   BIGINT UNSIGNED NOT NULL COMMENT '版块ID',
  `created_at` DATETIME        NOT NULL,
  PRIMARY KEY (`user_id`, `board_id`),
  KEY `idx_board_follows_board` (`board_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户关注版块表';

-- -----------------------------------------------------------------------------
-- 5. 主题帖子表 (threads)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `threads` (
  `id`                 BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主题ID',
  `board_id`           BIGINT UNSIGNED NOT NULL COMMENT '所属版块ID',
  `user_id`            BIGINT UNSIGNED NOT NULL COMMENT '楼主用户ID',
  `title`              VARCHAR(120)    NOT NULL COMMENT '主题标题',
  `content_md`         MEDIUMTEXT      NOT NULL COMMENT 'Markdown 原文',
  `content_html`       MEDIUMTEXT      NOT NULL COMMENT '后端消毒后的安全 HTML',
  `tags_json`          JSON            DEFAULT NULL COMMENT '标签数组 JSON，如 ["经验分享","教程"]',
  `is_pinned`          TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否置顶：0否 1是',
  `is_digest`          TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否精华：0否 1是',
  `is_locked`          TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否锁定禁止回复：0否 1是',
  `views_count`        INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '浏览量（由 Redis 定时聚合写入）',
  `likes_count`        INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '点赞数',
  `replies_count`      INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '回复数',
  `accepted_reply_id`  BIGINT UNSIGNED DEFAULT NULL COMMENT '采纳的最佳答案回复ID',
  `bounty_coins`       INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '悬赏铜币（0表示普通主题）',
  `bounty_paid`        TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '悬赏是否已发放/退还：0未结 1已结',
  `tips_total`         INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '累计收到打赏铜币',
  `last_reply_user_id` BIGINT UNSIGNED DEFAULT NULL COMMENT '最后回复用户ID',
  `last_reply_at`      DATETIME        DEFAULT NULL COMMENT '最后回复时间',
  `bumped_at`          DATETIME        NOT NULL COMMENT '排序时间戳（新回复/顶帖卡更新）',
  `deleted_at`         DATETIME        DEFAULT NULL COMMENT '软删除时间',
  `created_at`         DATETIME        NOT NULL COMMENT '发布时间',
  `updated_at`         DATETIME        NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_threads_home_feed` (`deleted_at`, `is_pinned` DESC, `bumped_at` DESC),
  KEY `idx_threads_board_feed` (`board_id`, `deleted_at`, `is_pinned` DESC, `bumped_at` DESC),
  KEY `idx_threads_digest` (`is_digest`, `deleted_at`, `bumped_at` DESC),
  KEY `idx_threads_user` (`user_id`, `deleted_at`, `created_at` DESC),
  KEY `idx_threads_hot` (`deleted_at`, `replies_count` DESC, `views_count` DESC),
  FULLTEXT KEY `ft_threads_title` (`title`) WITH PARSER ngram
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='主题帖子表';

-- -----------------------------------------------------------------------------
-- 6. 楼层回复表 (replies)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `replies` (
  `id`             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '回复ID',
  `thread_id`      BIGINT UNSIGNED NOT NULL COMMENT '所属主题ID',
  `user_id`        BIGINT UNSIGNED NOT NULL COMMENT '回复用户ID',
  `floor_num`      INT UNSIGNED    NOT NULL COMMENT '楼层号（从2开始）',
  `quote_reply_id` BIGINT UNSIGNED DEFAULT NULL COMMENT '引用的父楼层回复ID',
  `content_md`     TEXT            NOT NULL COMMENT '回复 Markdown 原文',
  `content_html`   TEXT            NOT NULL COMMENT '后端消毒后的安全 HTML',
  `likes_count`    INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '楼层点赞数',
  `tips_total`     INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '楼层累计获赏铜币',
  `deleted_at`     DATETIME        DEFAULT NULL COMMENT '软删除时间',
  `created_at`     DATETIME        NOT NULL,
  `updated_at`     DATETIME        NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_replies_thread_floor` (`thread_id`, `floor_num`),
  KEY `idx_replies_thread_list` (`thread_id`, `deleted_at`, `floor_num` ASC),
  KEY `idx_replies_user` (`user_id`, `deleted_at`, `created_at` DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='主题楼层回复表';

-- -----------------------------------------------------------------------------
-- 7. 主题点赞表 (thread_likes)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `thread_likes` (
  `user_id`    BIGINT UNSIGNED NOT NULL COMMENT '用户ID',
  `thread_id`  BIGINT UNSIGNED NOT NULL COMMENT '主题ID',
  `created_at` DATETIME        NOT NULL,
  PRIMARY KEY (`user_id`, `thread_id`),
  KEY `idx_thread_likes_thread` (`thread_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='主题点赞记录表';

-- -----------------------------------------------------------------------------
-- 8. 楼层点赞表 (reply_likes)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `reply_likes` (
  `user_id`    BIGINT UNSIGNED NOT NULL COMMENT '用户ID',
  `reply_id`   BIGINT UNSIGNED NOT NULL COMMENT '回复ID',
  `created_at` DATETIME        NOT NULL,
  PRIMARY KEY (`user_id`, `reply_id`),
  KEY `idx_reply_likes_reply` (`reply_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='楼层点赞记录表';

-- -----------------------------------------------------------------------------
-- 9. 主题收藏表 (bookmarks)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `bookmarks` (
  `user_id`    BIGINT UNSIGNED NOT NULL COMMENT '用户ID',
  `thread_id`  BIGINT UNSIGNED NOT NULL COMMENT '主题ID',
  `created_at` DATETIME        NOT NULL,
  PRIMARY KEY (`user_id`, `thread_id`),
  KEY `idx_bookmarks_user_time` (`user_id`, `created_at` DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户收藏主题表';

-- -----------------------------------------------------------------------------
-- 9b. 主题隐藏内容铜币解锁记录表 (thread_unlocks)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `thread_unlocks` (
  `user_id`    BIGINT UNSIGNED NOT NULL COMMENT '购买解锁的用户ID',
  `thread_id`  BIGINT UNSIGNED NOT NULL COMMENT '解锁的主题ID',
  `author_id`  BIGINT UNSIGNED NOT NULL COMMENT '收益作者用户ID',
  `coins`      INT UNSIGNED    NOT NULL COMMENT '实付铜币数',
  `created_at` DATETIME        NOT NULL,
  PRIMARY KEY (`user_id`, `thread_id`),
  KEY `idx_thread_unlocks_thread` (`thread_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='主题隐藏内容铜币解锁记录表';

-- -----------------------------------------------------------------------------
-- 10. 铜币流水账本表 (coin_logs) - 不可变追加日志
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `coin_logs` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '流水ID',
  `user_id`       BIGINT UNSIGNED NOT NULL COMMENT '用户ID',
  `delta`         INT             NOT NULL COMMENT '变动额（正数收入，负数支出）',
  `balance_after` INT UNSIGNED    NOT NULL COMMENT '变动后余额快照',
  `biz_type`      VARCHAR(32)     NOT NULL COMMENT '业务类型：checkin/post/reply/tip_out/tip_in/role/invite/retro_checkin',
  `biz_id`        BIGINT UNSIGNED DEFAULT NULL COMMENT '关联业务主键ID（帖子ID/勋章ID等）',
  `reason`        VARCHAR(255)    NOT NULL COMMENT '可读变动说明',
  `created_at`    DATETIME        NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_coin_logs_user_id` (`user_id`, `id` DESC),
  KEY `idx_coin_logs_biz` (`biz_type`, `biz_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='铜币收支流水账本表';

-- -----------------------------------------------------------------------------
-- 11. 社区荣誉成就配置表 (achievements)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `achievements` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '成就ID',
  `code`        VARCHAR(32)     NOT NULL COMMENT '成就唯一编码',
  `name`        VARCHAR(32)     NOT NULL COMMENT '成就名称',
  `description` VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '成就解锁条件说明',
  `icon`        VARCHAR(255)    NOT NULL DEFAULT '/static/medals/medal-patron.svg' COMMENT '成就图标：图片路径/URL、BI 类名或 Emoji',
  `tone`        VARCHAR(32)     NOT NULL DEFAULT 'medal-gold' COMMENT '徽章配色类名',
  `metric`      VARCHAR(32)     NOT NULL DEFAULT 'manual' COMMENT '自动解锁指标类型',
  `threshold`   INT UNSIGNED    NOT NULL DEFAULT 1 COMMENT '解锁阈值',
  `sort_order`  INT             NOT NULL DEFAULT 100 COMMENT '排序值（越小越靠前）',
  `is_active`   TINYINT(1)      NOT NULL DEFAULT 1 COMMENT '是否启用：1启用 0停用',
  `created_at`  DATETIME        NOT NULL COMMENT '创建时间',
  `updated_at`  DATETIME        NOT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_achievements_code` (`code`),
  KEY `idx_achievements_active_sort` (`is_active`, `sort_order`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='社区荣誉成就配置表';

-- -----------------------------------------------------------------------------
-- 13. 注册邀请码表 (invite_codes)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `invite_codes` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '邀请码ID',
  `code`       VARCHAR(32)     NOT NULL COMMENT '邀请码，如 KUBBS-A1B2-C3D4',
  `creator_id` BIGINT UNSIGNED NOT NULL COMMENT '兑换生成者用户ID',
  `used_by`    BIGINT UNSIGNED DEFAULT NULL COMMENT '使用者用户ID',
  `used_at`    DATETIME        DEFAULT NULL COMMENT '使用时间',
  `created_at` DATETIME        NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_invite_codes_code` (`code`),
  KEY `idx_invite_codes_creator` (`creator_id`, `created_at` DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='社区注册邀请码表';

-- -----------------------------------------------------------------------------
-- 14. 站内通知表 (notifications)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `notifications` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '通知ID',
  `user_id`    BIGINT UNSIGNED NOT NULL COMMENT '接收用户ID',
  `actor_id`   BIGINT UNSIGNED DEFAULT NULL COMMENT '触发者用户ID（系统通知为空）',
  `type`       VARCHAR(24)     NOT NULL COMMENT '类型：reply/quote/like/tip/system',
  `title`      VARCHAR(255)    NOT NULL COMMENT '通知标题摘要',
  `content`    VARCHAR(500)    NOT NULL DEFAULT '' COMMENT '通知补充正文（支持多行）',
  `link`       VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '跳转路径（留空则无跳转）',
  `is_read`    TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否已读：0未读 1已读',
  `created_at` DATETIME        NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_notifications_user_read` (`user_id`, `is_read`, `id` DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='站内通知表';

-- -----------------------------------------------------------------------------
-- 15. 站内私信表 (direct_messages)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `direct_messages` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '私信ID',
  `conv_key`    VARCHAR(64)     NOT NULL COMMENT '会话键：min(sender,receiver):max(sender,receiver)',
  `sender_id`   BIGINT UNSIGNED NOT NULL COMMENT '发送者用户ID',
  `receiver_id` BIGINT UNSIGNED NOT NULL COMMENT '接收者用户ID',
  `content`     TEXT            NOT NULL COMMENT '私信正文',
  `is_read`     TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '接收者是否已读：0否 1是',
  `created_at`  DATETIME        NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_dm_conv_id` (`conv_key`, `id` DESC),
  KEY `idx_dm_receiver_read` (`receiver_id`, `is_read`, `created_at` DESC),
  KEY `idx_dm_sender` (`sender_id`, `created_at` DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='站内私信表';

-- -----------------------------------------------------------------------------
-- 16. 广告位配置表 (ad_slots)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `ad_slots` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '广告ID',
  `slot_key`    VARCHAR(64)     NOT NULL COMMENT '广告位标识：home-banner/sidebar-card/thread-inline/board-banner',
  `variant`     VARCHAR(16)     NOT NULL DEFAULT 'banner' COMMENT '展现形态：banner/card',
  `tag`         VARCHAR(32)     NOT NULL DEFAULT '赞助商' COMMENT '右上角标签文案',
  `badge`       VARCHAR(32)     NOT NULL DEFAULT '' COMMENT '卡片视觉角标（card模式用）',
  `headline`    VARCHAR(100)    NOT NULL DEFAULT '' COMMENT '卡片视觉主标（card模式用）',
  `title`       VARCHAR(160)    NOT NULL COMMENT '广告标题',
  `description` VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '广告副标题/描述',
  `cta_text`    VARCHAR(32)     NOT NULL DEFAULT '了解详情' COMMENT '按钮文案',
  `target_url`  VARCHAR(255)    NOT NULL COMMENT '点击跳转链接',
  `is_active`   TINYINT(1)      NOT NULL DEFAULT 1 COMMENT '是否启用：1启用 0停用',
  `start_at`    DATETIME        DEFAULT NULL COMMENT '投放开始时间（空为立即）',
  `end_at`      DATETIME        DEFAULT NULL COMMENT '投放结束时间（空为长期）',
  `created_at`  DATETIME        NOT NULL,
  `updated_at`  DATETIME        NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_ad_slots_key_active` (`slot_key`, `is_active`, `start_at`, `end_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='社区广告位配置表';

-- -----------------------------------------------------------------------------
-- 17. 主题投票表 (polls)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `polls` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '投票ID',
  `thread_id`    BIGINT UNSIGNED NOT NULL COMMENT '关联主题ID（每帖最多一个投票）',
  `title`        VARCHAR(120)    NOT NULL COMMENT '投票问题标题',
  `is_multiple`  TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否多选：0单选 1多选',
  `total_voters` INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '参与投票总人数',
  `expires_at`   DATETIME        DEFAULT NULL COMMENT '截止时间（NULL表示长期有效）',
  `created_at`   DATETIME        NOT NULL COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_polls_thread_id` (`thread_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='主题投票主表';

-- -----------------------------------------------------------------------------
-- 18. 投票选项表 (poll_options)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `poll_options` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '选项ID',
  `poll_id`     BIGINT UNSIGNED NOT NULL COMMENT '所属投票ID',
  `label`       VARCHAR(100)    NOT NULL COMMENT '选项文案',
  `votes_count` INT UNSIGNED    NOT NULL DEFAULT 0 COMMENT '得票数',
  `sort_order`  INT             NOT NULL DEFAULT 0 COMMENT '排序号',
  `created_at`  DATETIME        NOT NULL COMMENT '创建时间',
  PRIMARY KEY (`id`),
  KEY `idx_poll_options_poll` (`poll_id`, `sort_order`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='投票选项表';

-- -----------------------------------------------------------------------------
-- 19. 投票记录表 (poll_votes)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `poll_votes` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '记录ID',
  `poll_id`    BIGINT UNSIGNED NOT NULL COMMENT '投票ID',
  `option_id`  BIGINT UNSIGNED NOT NULL COMMENT '选项ID',
  `user_id`    BIGINT UNSIGNED NOT NULL COMMENT '投票用户ID',
  `created_at` DATETIME        NOT NULL COMMENT '投票时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_poll_votes_user_opt` (`poll_id`, `user_id`, `option_id`),
  KEY `idx_poll_votes_user` (`poll_id`, `user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户投票记录表';

-- -----------------------------------------------------------------------------
-- 20. RBAC 角色表 (roles)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `roles` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '角色ID',
  `code`        VARCHAR(32)     NOT NULL COMMENT '角色唯一编码，如 super_admin/moderator/operator',
  `name`        VARCHAR(64)     NOT NULL COMMENT '角色名称',
  `description` VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '角色说明',
  `created_at`  DATETIME        NOT NULL COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_roles_code` (`code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='RBAC 角色表';

-- -----------------------------------------------------------------------------
-- 21. RBAC 权限节点表 (permissions)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `permissions` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '权限节点ID',
  `code`        VARCHAR(64)     NOT NULL COMMENT '权限节点编码，如 admin.threads.manage',
  `group_name`  VARCHAR(32)     NOT NULL COMMENT '所属分组',
  `name`        VARCHAR(64)     NOT NULL COMMENT '权限名称',
  `description` VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '权限说明',
  `created_at`  DATETIME        NOT NULL COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_permissions_code` (`code`),
  KEY `idx_permissions_group` (`group_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='RBAC 权限节点表';

-- -----------------------------------------------------------------------------
-- 22. 角色-权限关联表 (role_permissions)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `role_permissions` (
  `role_id`       BIGINT UNSIGNED NOT NULL COMMENT '角色ID',
  `permission_id` BIGINT UNSIGNED NOT NULL COMMENT '权限节点ID',
  `created_at`    DATETIME        NOT NULL COMMENT '分配时间',
  PRIMARY KEY (`role_id`, `permission_id`),
  KEY `idx_rp_perm` (`permission_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='角色权限关联表';

-- -----------------------------------------------------------------------------
-- 23. 用户-角色关联表 (user_roles)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `user_roles` (
  `user_id`    BIGINT UNSIGNED NOT NULL COMMENT '用户ID',
  `role_id`    BIGINT UNSIGNED NOT NULL COMMENT '角色ID',
  `created_at` DATETIME        NOT NULL COMMENT '分配时间',
  PRIMARY KEY (`user_id`, `role_id`),
  KEY `idx_ur_role` (`role_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户角色关联表';

-- -----------------------------------------------------------------------------
-- 24. 后台操作审计日志表 (audit_logs)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `audit_logs` (
  `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '日志ID',
  `operator_id`     BIGINT UNSIGNED NOT NULL COMMENT '操作人用户ID',
  `operator_name`   VARCHAR(32)     NOT NULL COMMENT '操作人用户名快照',
  `permission_code` VARCHAR(64)     NOT NULL COMMENT '触发的权限节点编码',
  `action`          VARCHAR(64)     NOT NULL COMMENT '动作标识，如 thread.pin/user.ban/rbac.update',
  `target_type`     VARCHAR(32)     NOT NULL DEFAULT '' COMMENT '操作对象类型：user/thread/board/ad/role',
  `target_id`       BIGINT UNSIGNED DEFAULT NULL COMMENT '操作对象ID',
  `detail`          VARCHAR(500)    NOT NULL DEFAULT '' COMMENT '操作详情摘要',
  `ip`              VARCHAR(64)     NOT NULL DEFAULT '' COMMENT '操作人IP',
  `created_at`      DATETIME        NOT NULL COMMENT '操作时间',
  PRIMARY KEY (`id`),
  KEY `idx_audit_logs_operator` (`operator_id`, `id` DESC),
  KEY `idx_audit_logs_action` (`action`, `id` DESC),
  KEY `idx_audit_logs_created` (`created_at` DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='后台操作审计日志表';

-- -----------------------------------------------------------------------------
-- 25. 商城实用道具配置表 (shop_items)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `shop_items` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '道具ID',
  `code`        VARCHAR(32)     NOT NULL COMMENT '道具唯一编码：custom_role/invite_code/retro_checkin',
  `name`        VARCHAR(64)     NOT NULL COMMENT '道具展示名称',
  `icon`        VARCHAR(64)     NOT NULL DEFAULT 'bi-stars' COMMENT 'Bootstrap Icons 类名',
  `tone`        VARCHAR(32)     NOT NULL DEFAULT 'node-blue' COMMENT '图标配色类名',
  `price`       INT UNSIGNED    NOT NULL COMMENT '兑换所需铜币',
  `description` VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '道具说明',
  `config_json` JSON            DEFAULT NULL COMMENT '扩展参数JSON，如 {"hours":24,"max_slots":3}',
  `sort_order`  INT             NOT NULL DEFAULT 100 COMMENT '排序值',
  `is_active`   TINYINT(1)      NOT NULL DEFAULT 1 COMMENT '是否上架：1上架 0下架',
  `created_at`  DATETIME        NOT NULL COMMENT '创建时间',
  `updated_at`  DATETIME        NOT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_shop_items_code` (`code`),
  KEY `idx_shop_items_active_sort` (`is_active`, `sort_order`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='商城实用道具配置表';

-- -----------------------------------------------------------------------------
-- 26. 全站系统消息广播表 (system_announcements) - 读扩散只写1条
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `system_announcements` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '系统消息ID',
  `title`       VARCHAR(160)    NOT NULL COMMENT '消息标题',
  `content`     VARCHAR(500)    NOT NULL DEFAULT '' COMMENT '消息补充详情（支持多行）',
  `link`        VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '点击跳转路径（留空则无跳转）',
  `sender_id`   BIGINT UNSIGNED NOT NULL COMMENT '发送管理员ID',
  `sender_name` VARCHAR(32)     NOT NULL COMMENT '发送管理员用户名',
  `is_active`   TINYINT(1)      NOT NULL DEFAULT 1 COMMENT '状态：1有效 0已撤回',
  `created_at`  DATETIME        NOT NULL COMMENT '发布时间',
  PRIMARY KEY (`id`),
  KEY `idx_sys_ann_active_created` (`is_active`, `created_at` DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='全站系统消息广播表';

-- -----------------------------------------------------------------------------
-- 27. 全站系统消息已读记录表 (announcement_reads)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `announcement_reads` (
  `user_id`         BIGINT UNSIGNED NOT NULL COMMENT '用户ID',
  `announcement_id` BIGINT UNSIGNED NOT NULL COMMENT '系统消息ID',
  `read_at`         DATETIME        NOT NULL COMMENT '已读时间',
  PRIMARY KEY (`user_id`, `announcement_id`),
  KEY `idx_ann_reads_ann` (`announcement_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户已读全站系统消息记录表';

-- -----------------------------------------------------------------------------
-- 28. 站点全局配置表 (site_settings)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `site_settings` (
  `key_name`   VARCHAR(64) NOT NULL COMMENT '配置键名',
  `val`        TEXT        NOT NULL COMMENT '配置值',
  `updated_at` DATETIME    NOT NULL COMMENT '更新时间',
  PRIMARY KEY (`key_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='站点全局配置表';

-- -----------------------------------------------------------------------------
-- 29. 内容举报审核表 (reports)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `reports` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '举报ID',
  `reporter_id` BIGINT UNSIGNED NOT NULL COMMENT '举报人用户ID',
  `target_type` VARCHAR(16)     NOT NULL COMMENT '举报对象类型：thread/reply',
  `target_id`   BIGINT UNSIGNED NOT NULL COMMENT '举报对象ID',
  `reason`      VARCHAR(64)     NOT NULL COMMENT '举报原因分类',
  `detail`      VARCHAR(300)    NOT NULL DEFAULT '' COMMENT '补充说明',
  `status`      TINYINT         NOT NULL DEFAULT 0 COMMENT '状态：0待处理 1已处理(删帖) 2已驳回',
  `handler_id`  BIGINT UNSIGNED DEFAULT NULL COMMENT '处理管理员ID',
  `handle_note` VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '处理备注',
  `created_at`  DATETIME        NOT NULL COMMENT '举报时间',
  `handled_at`  DATETIME        DEFAULT NULL COMMENT '处理时间',
  PRIMARY KEY (`id`),
  KEY `idx_reports_status_created` (`status`, `id` DESC),
  KEY `idx_reports_target` (`target_type`, `target_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='内容举报审核表';

-- -----------------------------------------------------------------------------
-- 30. 用户关注关系表 (user_follows)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `user_follows` (
  `follower_id` BIGINT UNSIGNED NOT NULL COMMENT '关注者ID',
  `followee_id` BIGINT UNSIGNED NOT NULL COMMENT '被关注者ID',
  `created_at`  DATETIME        NOT NULL COMMENT '关注时间',
  PRIMARY KEY (`follower_id`, `followee_id`),
  KEY `idx_user_follows_followee` (`followee_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户关注关系表';

-- -----------------------------------------------------------------------------
-- 31. 友情链接表 (friend_links)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `friend_links` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '友链ID',
  `name`        VARCHAR(64)     NOT NULL COMMENT '站点名称',
  `url`         VARCHAR(255)    NOT NULL COMMENT '链接地址',
  `description` VARCHAR(200)    NOT NULL DEFAULT '' COMMENT '站点简介',
  `sort_order`  INT             NOT NULL DEFAULT 100 COMMENT '排序值',
  `is_active`   TINYINT(1)      NOT NULL DEFAULT 1 COMMENT '是否展示：1展示 0隐藏',
  `created_at`  DATETIME        NOT NULL COMMENT '创建时间',
  PRIMARY KEY (`id`),
  KEY `idx_friend_links_active_sort` (`is_active`, `sort_order`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='社区友情链接表';

-- -----------------------------------------------------------------------------
-- 32. 版块分类表 (board_categories) - 通用动态分区与首页 Tab
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `board_categories` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '分类ID',
  `code`         VARCHAR(32)     NOT NULL COMMENT '分类唯一标识，如 tech/life/qa',
  `name`         VARCHAR(64)     NOT NULL COMMENT '分类名称（用于首页Tab与版块分区）',
  `show_on_home` TINYINT(1)      NOT NULL DEFAULT 1 COMMENT '是否在首页顶部Tab展示：1是 0否',
  `sort_order`   INT             NOT NULL DEFAULT 100 COMMENT '排序值（越小越靠前）',
  `is_active`    TINYINT(1)      NOT NULL DEFAULT 1 COMMENT '状态：1启用 0停用',
  `created_at`   DATETIME        NOT NULL COMMENT '创建时间',
  `updated_at`   DATETIME        NOT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_board_categories_code` (`code`),
  KEY `idx_board_categories_active_sort` (`is_active`, `sort_order`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='通用版块分类表';

-- =============================================================================
-- 初始化基础种子数据（可重复安全执行）
-- =============================================================================

INSERT IGNORE INTO `board_categories` (`code`, `name`, `show_on_home`, `sort_order`, `is_active`, `created_at`, `updated_at`) VALUES
('tech',     '技术与数码', 1, 10, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('share',    '创作与分享', 1, 20, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('life',     '生活与闲聊', 1, 30, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('official', '站务公告',   0, 40, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00');

INSERT IGNORE INTO `boards` (`slug`, `group_name`, `category`, `name`, `description`, `notice`, `icon`, `tone`, `sort_order`, `post_perm`, `min_post_level`, `min_post_days`, `allow_reply`, `created_at`, `updated_at`) VALUES
('official-news',  '站务与社区引导', 'official', '站务公告', '社区重大通知、版规修订、功能更新与意见反馈。',         '重要站务通知请以管理员发帖为准，意见建议可在本版直接反馈。', 'bi-megaphone',       'node-rose',   10, 'staff_only', 1, 0, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('tech-dev',       '技术与数码交流', 'tech',     '技术讨论', '编程开发、架构设计、效率工具、AI 应用与开源项目交流。', '分享代码或配置片段请使用代码块格式，敏感信息请提前脱敏。',   'bi-code-slash',      'node-indigo', 20, 'all',        1, 0, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('tech-digital',   '技术与数码交流', 'tech',     '数码好物', '手机电脑、桌面外设、影音器材、选购建议与开箱评测。',   '分享开箱评测欢迎附上真实使用感受与优缺点总结。',             'bi-laptop',          'node-blue',   30, 'all',        1, 0, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('share-qa',       '创作与经验分享', 'share',    '问答互助', '学习工作与日常疑难杂症互助区，支持铜币悬赏与最佳答案。', '提问请尽量描述清楚背景与已尝试方案，解决后别忘采纳最佳答案。', 'bi-question-circle', 'node-teal',   40, 'all',        1, 0, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('share-showcase', '创作与经验分享', 'share',    '作品展示', '个人项目、摄影图文、原创文章、设计作品与读书笔记。',   '鼓励原创分享，欢迎展示你的作品与创作思路，禁止纯推广引流。', 'bi-lightbulb',       'node-amber',  50, 'all',        1, 0, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('life-tea',       '生活与日常闲聊', 'life',     '社区茶馆', '日常随笔、美食旅行、影视音乐与轻松愉快的社区闲聊。',   '茶馆主打轻松友善的日常交流，理性讨论，拒绝人身攻击。',       'bi-cup-hot',         'node-slate',  60, 'all',        1, 0, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('life-market',    '生活与日常闲聊', 'life',     '闲置交流', '成员个人闲置好物、书籍与数码配件流转分享。',           '发布请标明 [出]/[收]、成色与价格，仅限个人闲置交易。',       'bi-bag-check',       'node-green',  70, 'all',        2, 0, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00');

INSERT IGNORE INTO `achievements` (`code`, `name`, `description`, `icon`, `tone`, `metric`, `threshold`, `sort_order`, `is_active`, `created_at`, `updated_at`) VALUES
('founder',        '创始元老', '前 100 号注册成员',                 '/static/medals/medal-patron.svg',  'medal-gold',   'user_id_lte',     100, 10, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('first_post',     '首帖破冰', '发表第 1 篇社区主题',               '/static/medals/medal-pioneer.svg', 'medal-indigo', 'threads_count',   1,   20, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('digest_writer',  '精华写手', '至少 1 篇主题入选精华',             '/static/medals/medal-writer.svg',  'medal-rose',   'digest_count',    1,   30, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('helpful_solver', '热心解答', '累计 3 次回复被采纳为最佳答案',     '/static/medals/medal-helper.svg',  'medal-teal',   'best_answers',    3,   40, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('popular_author', '高赞作者', '主题与回复累计获赞达到 20 次',      'bi-heart-fill',                    'medal-rose',   'total_likes',     20,  50, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('streak_7',       '持之以恒', '连续签到达到 7 天',                 '/static/medals/medal-owl.svg',     'medal-slate',  'checkin_streak',  7,   60, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('reputation_250', '社区中坚', '社区威望达到 250',                  'bi-trophy-fill',                   'medal-gold',   'reputation',      250, 70, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('social_star',    '人气坛友', '拥有至少 5 位社区粉丝',             '/static/medals/medal-life.svg',    'medal-green',  'followers_count', 5,   80, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00');

INSERT IGNORE INTO `ad_slots` (`slot_key`, `variant`, `tag`, `badge`, `headline`, `title`, `description`, `cta_text`, `target_url`, `is_active`, `created_at`, `updated_at`) VALUES
('home-banner',   'banner', '社区公告',   '',         '',                 '欢迎来到 KuBBS 社区 · 理性交流、友善分享',             '可在后台「广告位管理」自定义本条横幅内容或随时关闭展示。',                   '逛逛版块', '/boards',        0, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('sidebar-card',  'card',   '社区推荐',   '积分商城', '铜币兑换专属荣誉', '欢迎体验社区积分商城',                                 '签到、发帖与解答问题赚取铜币，兑换专属勋章、自定义头衔与主页封面。',         '逛逛商城', '/shop',          1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('thread-inline', 'banner', '社区提示',   '',         '',                 '发帖提问可用「铜币悬赏」加速获得解答',                 '遇到棘手问题？开启悬赏后采纳最佳答案将自动打赏给热心成员。',                   '去发帖',   '/new',           1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('board-banner',  'banner', '合作推广',   '',         '',                 '社区版块展示位开放自定义配置',                         '支持版块定向横幅与侧边栏图文展示，后台可随时编辑与启停。',                     '联系站长', '/notifications', 0, '2026-11-27 00:00:00', '2026-11-27 00:00:00');

-- 初始化 RBAC 角色与权限节点
INSERT IGNORE INTO `roles` (`code`, `name`, `description`, `created_at`) VALUES
('super_admin', '超级管理员', '拥有系统全部后台管理与权限分配能力', '2026-11-27 00:00:00'),
('moderator',   '社区版主',   '负责主题置顶/加精/删帖、用户禁言与日志查看', '2026-11-27 00:00:00'),
('operator',    '社区运营',   '负责版块维护与社区广告位排期投放', '2026-11-27 00:00:00');

INSERT IGNORE INTO `permissions` (`code`, `group_name`, `name`, `description`, `created_at`) VALUES
('admin.dashboard',      '基础', '访问后台仪表盘', '允许进入管理后台并查看运行统计', '2026-11-27 00:00:00'),
('admin.users.view',     '用户', '查看用户列表',   '允许检索与浏览注册用户数据', '2026-11-27 00:00:00'),
('admin.users.manage',   '用户', '管理用户与铜币', '允许禁言/封禁用户、调整铜币与分配角色', '2026-11-27 00:00:00'),
('admin.threads.manage', '内容', '管理社区主题',   '允许置顶、加精、锁定与删除主题', '2026-11-27 00:00:00'),
('admin.boards.manage',  '运营', '管理社区版块',   '允许新增、编辑、排序与隐藏版块', '2026-11-27 00:00:00'),
('admin.ads.manage',     '运营', '管理广告位',     '允许新增、编辑与启停全站广告位', '2026-11-27 00:00:00'),
('admin.rbac.manage',    '系统', '权限节点配置',   '允许配置角色与权限节点的绑定关系', '2026-11-27 00:00:00'),
('admin.logs.view',      '系统', '查看操作日志',   '允许检索与审计后台管理操作日志', '2026-11-27 00:00:00');

INSERT IGNORE INTO `role_permissions` (`role_id`, `permission_id`, `created_at`)
SELECT r.id, p.id, '2026-11-27 00:00:00' FROM `roles` r CROSS JOIN `permissions` p WHERE r.code = 'super_admin';

INSERT IGNORE INTO `role_permissions` (`role_id`, `permission_id`, `created_at`)
SELECT r.id, p.id, '2026-11-27 00:00:00' FROM `roles` r JOIN `permissions` p
  ON p.code IN ('admin.dashboard', 'admin.users.view', 'admin.users.manage', 'admin.threads.manage', 'admin.logs.view')
 WHERE r.code = 'moderator';

INSERT IGNORE INTO `role_permissions` (`role_id`, `permission_id`, `created_at`)
SELECT r.id, p.id, '2026-11-27 00:00:00' FROM `roles` r JOIN `permissions` p
  ON p.code IN ('admin.dashboard', 'admin.boards.manage', 'admin.ads.manage')
 WHERE r.code = 'operator';

-- 初始化默认超级管理员账号：admin / admin123pass（首次登录后请及时修改密码）
INSERT IGNORE INTO `users` (`username`, `email`, `password_hash`, `avatar`, `cover`, `cover_pos_y`, `role_title`, `is_admin`, `bio`, `signature`, `coins`, `reputation`, `status`, `created_at`, `updated_at`) VALUES
('admin', 'admin@kubbs.local', '$2a$10$IlZ2G/H5X3x7kanvSK1jyuR1MtZspypkns2v6.Pkua5S7ZZzKYAPK', '/static/avatars/avatar-1.svg', '/static/covers/cover-p1.jpg', 50, '超级管理员', 1, '社区管理员', '欢迎来到社区', 1000, 0, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00');

INSERT IGNORE INTO `user_roles` (`user_id`, `role_id`, `created_at`)
SELECT u.id, r.id, '2026-11-27 00:00:00' FROM `users` u JOIN `roles` r
 WHERE u.username = 'admin' AND r.code = 'super_admin';

-- 初始化默认置顶欢迎主题（幂等写入）
INSERT IGNORE INTO `threads` (`id`, `board_id`, `user_id`, `title`, `content_md`, `content_html`, `tags_json`, `is_pinned`, `is_digest`, `is_locked`, `views_count`, `replies_count`, `likes_count`, `tips_total`, `last_reply_at`, `bumped_at`, `created_at`, `updated_at`)
SELECT 1, b.id, u.id,
       '欢迎来到 KuBBS 社区！新成员使用指南',
       '## 欢迎加入\n\n很高兴在这里与你相遇！你可以在这里分享技术见解、生活记录、好物评测，或发起问答悬赏与社区投票。\n\n### 快速上手\n- **每日签到**：在首页右侧点击签到，连续签到可获额外铜币与威望奖励。\n- **Markdown 创作**：发帖与回复均支持 GFM 语法、代码块高亮、图片上传与 `@用户名` 提醒。\n- **个人空间**：前往「账号设置」自定义头像与主页封面，并在个人主页解锁佩戴荣誉成就。\n\n> 管理员可登录后台 `/admin` 自定义站点名称、版块分类、发帖模板与荣誉成就。',
       '<h2>欢迎加入</h2><p>很高兴在这里与你相遇！你可以在这里分享技术见解、生活记录、好物评测，或发起问答悬赏与社区投票。</p><h3>快速上手</h3><ul><li><strong>每日签到</strong>：在首页右侧点击签到，连续签到可获额外铜币与威望奖励。</li><li><strong>Markdown 创作</strong>：发帖与回复均支持 GFM 语法、代码块高亮、图片上传与 <code>@用户名</code> 提醒。</li><li><strong>个人空间</strong>：前往「账号设置」自定义头像与主页封面，并在个人主页解锁佩戴荣誉成就。</li></ul><blockquote><p>管理员可登录后台 <code>/admin</code> 自定义站点名称、版块分类、发帖模板与荣誉成就。</p></blockquote>',
       '["欢迎","指南"]',
       1, 1, 0, 1, 0, 0, 0, '2026-11-27 00:00:00', '2026-11-27 00:00:00', '2026-11-27 00:00:00', '2026-11-27 00:00:00'
  FROM `boards` b JOIN `users` u
 WHERE b.slug = 'official-news' AND u.username = 'admin';

UPDATE `boards` SET `topics_count` = (SELECT COUNT(*) FROM `threads` WHERE `board_id` = `boards`.`id` AND `deleted_at` IS NULL) WHERE `slug` = 'official-news';

INSERT IGNORE INTO `shop_items` (`code`, `name`, `icon`, `tone`, `price`, `description`, `config_json`, `sort_order`, `is_active`, `created_at`, `updated_at`) VALUES
('custom_role', '自定义头衔卡',   'bi-person-badge-fill',      'node-amber', 60,  '修改用户名旁的专属头衔，全站帖子与主页即时生效。',     '{"min_len":2,"max_len":8,"style_mode":"auto","tone":"role-indigo","icon":"auto","shape":"rounded","glow":true}',  20, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('invite_code', '社区注册邀请码', 'bi-ticket-perforated-fill', 'node-green', 100, '生成一枚专属注册邀请码，可分享给好友免审核加入社区。', '{"prefix":"KUBBS"}',         30, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('retro_checkin','每日签到补签卡', 'bi-calendar-plus-fill',     'node-teal',  20,  '支持补签近 3 天内漏签日期（每月限用 3 次，不可早于注册日），守护连续签到记录。', '{"max_days_ago":3,"monthly_limit":3}', 40, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00');

INSERT IGNORE INTO `site_settings` (`key_name`, `val`, `updated_at`) VALUES
('site_name',              'KuBBS 社区',                           '2026-11-27 00:00:00'),
('site_description',       '回归纯粹交流与分享的中文社区',         '2026-11-27 00:00:00'),
('site_keywords',          'KuBBS,中文社区,论坛,讨论,分享',         '2026-11-27 00:00:00'),
('site_since',             '2026',                                 '2026-11-27 00:00:00'),
('icp_number',             '',                                     '2026-11-27 00:00:00'),
('site_logo',              '/static/icons/site-1.svg',             '2026-11-27 00:00:00'),
('site_favicon',           '/static/icons/site-1.svg',             '2026-11-27 00:00:00'),
('site_announcement',      '',                                     '2026-11-27 00:00:00'),
('allow_register',         '1',                                    '2026-11-27 00:00:00'),
('require_invite_code',    '0',                                    '2026-11-27 00:00:00'),
('register_coins',         '80',                                   '2026-11-27 00:00:00'),
('register_reputation',    '5',                                    '2026-11-27 00:00:00'),
('default_role_title',     '注册会员',                             '2026-11-27 00:00:00'),
('default_user_bio',       '这位坛友很低调，还没有填写个人简介。', '2026-11-27 00:00:00'),
('default_user_signature', 'Sent from KuBBS 社区',                 '2026-11-27 00:00:00'),
('post_coins',             '10',                                   '2026-11-27 00:00:00'),
('reply_coins',            '2',                                    '2026-11-27 00:00:00'),
('checkin_coins',          '5',                                    '2026-11-27 00:00:00'),
('streak_7_bonus',         '20',                                   '2026-11-27 00:00:00'),
('avatar_upload_coins',    '20',                                   '2026-11-27 00:00:00'),
('cover_upload_coins',     '30',                                   '2026-11-27 00:00:00'),
('daily_rep_cap',          '50',                                   '2026-11-27 00:00:00'),
('post_rep',               '3',                                    '2026-11-27 00:00:00'),
('reply_rep',              '1',                                    '2026-11-27 00:00:00'),
('like_rep',               '2',                                    '2026-11-27 00:00:00'),
('checkin_rep',            '1',                                    '2026-11-27 00:00:00'),
('digest_rep',             '20',                                   '2026-11-27 00:00:00'),
('accept_answer_coins',    '10',                                   '2026-11-27 00:00:00'),
('accept_answer_rep',      '10',                                   '2026-11-27 00:00:00'),
('bounty_accept_rep',      '15',                                   '2026-11-27 00:00:00'),
('hot_replies_threshold',  '10',                                   '2026-11-27 00:00:00'),
('hot_views_threshold',    '100',                                  '2026-11-27 00:00:00'),
('sensitive_mode',         'block',                                '2026-11-27 00:00:00'),
('sensitive_words',        '',                                     '2026-11-27 00:00:00'),
('captcha_trigger',        'smart',                                '2026-11-27 00:00:00'),
('captcha_type',           'alphanum',                             '2026-11-27 00:00:00'),
('captcha_style',          'scan_anim',                            '2026-11-27 00:00:00'),
('captcha_noise_level',    '2',                                    '2026-11-27 00:00:00'),
('captcha_palette',        'adaptive',                             '2026-11-27 00:00:00'),
('captcha_length',         '4',                                    '2026-11-27 00:00:00'),
('captcha_speed',          '1.0',                                  '2026-11-27 00:00:00'),
('theme_palette',          'warm-teal',                            '2026-11-27 00:00:00'),
('default_theme',          'light',                                '2026-11-27 00:00:00'),
('page_size',              '20',                                   '2026-11-27 00:00:00'),
('custom_head_html',       '',                                     '2026-11-27 00:00:00'),
('footer_text',            'KuBBS · 回归纯粹交流的中文社区',        '2026-11-27 00:00:00');

CREATE TABLE IF NOT EXISTS `user_levels` (
  `level`               TINYINT UNSIGNED NOT NULL COMMENT '等级编号（1~8）',
  `name`                VARCHAR(32)      NOT NULL COMMENT '等级称号',
  `min_reputation`      INT UNSIGNED     NOT NULL DEFAULT 0 COMMENT '升级所需最低威望',
  `tone`                VARCHAR(32)      NOT NULL DEFAULT 'lv-slate' COMMENT '徽章配色类名',
  `avatar_discount`     TINYINT UNSIGNED NOT NULL DEFAULT 100 COMMENT '自定义头像折扣百分比（0免费 50五折 100原价）',
  `cover_discount`      TINYINT UNSIGNED NOT NULL DEFAULT 100 COMMENT '自定义封面折扣百分比（0免费 50五折 100原价）',
  `checkin_bonus_coins` INT UNSIGNED     NOT NULL DEFAULT 0 COMMENT '每日签到额外奖励铜币',
  `updated_at`          DATETIME         NOT NULL,
  PRIMARY KEY (`level`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户等级与权益配置表';

INSERT IGNORE INTO `user_levels` (`level`, `name`, `min_reputation`, `tone`, `avatar_discount`, `cover_discount`, `checkin_bonus_coins`, `updated_at`) VALUES
(1, '初来乍到', 0,    'lv-slate',  100, 100, 0, '2026-11-27 00:00:00'),
(2, '社区新人', 15,   'lv-teal',   100, 100, 1, '2026-11-27 00:00:00'),
(3, '活跃坛友', 50,   'lv-blue',   50,  100, 2, '2026-11-27 00:00:00'),
(4, '资深玩家', 120,  'lv-indigo', 50,  50,  3, '2026-11-27 00:00:00'),
(5, '社区中坚', 250,  'lv-purple', 0,   50,  4, '2026-11-27 00:00:00'),
(6, '坛中名宿', 500,  'lv-amber',  0,   0,   5, '2026-11-27 00:00:00'),
(7, '一代宗师', 1000, 'lv-rose',   0,   0,   6, '2026-11-27 00:00:00'),
(8, '传奇元老', 2000, 'lv-gold',   0,   0,   8, '2026-11-27 00:00:00');

CREATE TABLE IF NOT EXISTS `user_achievements` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `user_id`     BIGINT UNSIGNED NOT NULL COMMENT '用户ID',
  `code`        VARCHAR(32)     NOT NULL COMMENT '成就编码',
  `unlocked_at` DATETIME        NOT NULL COMMENT '解锁时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_user_achievements_user_code` (`user_id`, `code`),
  KEY `idx_user_achievements_user` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户自动解锁成就记录表';

CREATE TABLE IF NOT EXISTS `post_templates` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '模板ID',
  `code`       VARCHAR(32)     NOT NULL COMMENT '模板唯一编码',
  `name`       VARCHAR(64)     NOT NULL COMMENT '模板名称',
  `icon`       VARCHAR(64)     NOT NULL DEFAULT 'bi-file-earmark-text' COMMENT 'Bootstrap Icons 图标类名',
  `title_hint` VARCHAR(120)    NOT NULL DEFAULT '' COMMENT '标题输入框占位示例',
  `content_md` TEXT            NOT NULL COMMENT 'Markdown 正文模板',
  `sort_order` INT             NOT NULL DEFAULT 100 COMMENT '排序值（越小越靠前）',
  `is_active`  TINYINT(1)      NOT NULL DEFAULT 1 COMMENT '是否启用：1启用 0停用',
  `created_at` DATETIME        NOT NULL COMMENT '创建时间',
  `updated_at` DATETIME        NOT NULL COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_post_templates_code` (`code`),
  KEY `idx_post_templates_active_sort` (`is_active`, `sort_order`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='发帖参考模板表';

INSERT IGNORE INTO `post_templates` (`code`, `name`, `icon`, `title_hint`, `content_md`, `sort_order`, `is_active`, `created_at`, `updated_at`) VALUES
('qa',       '提问求助', 'bi-question-circle', '例如：[求助] Docker 启动后连接数据库报 connection refused', '## 问题背景\n简要说明你遇到的场景与目标。\n\n## 复现步骤 / 报错信息\n```\n粘贴关键日志或错误信息\n```\n\n## 已尝试的方案\n- 尝试 1：\n- 尝试 2：\n', 10, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('guide',    '教程分享', 'bi-journal-code',    '例如：零基础 10 分钟搭建个人博客完整指南',                  '## 适用场景\n简述本教程解决什么问题、适合哪些读者。\n\n## 准备工作\n- 环境 / 工具要求：\n\n## 操作步骤\n1. 第一步：\n```\n示例命令或代码\n```\n2. 第二步：\n\n## 注意事项\n总结常见坑点或补充建议。\n', 20, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('review',   '评测体验', 'bi-star-half',       '例如：入手两周真实体验分享，优缺点全解析',                  '## 入手背景\n购买渠道、价格与使用时长。\n\n## 亮点体验\n- 优点 1：\n- 优点 2：\n\n## 不足与槽点\n- 缺点 1：\n\n## 总结与建议\n适合哪些人入手，是否推荐。\n', 30, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('showcase', '作品展示', 'bi-rocket-takeoff',  '例如：做了一个轻量开源小工具，欢迎大家体验提建议',          '## 作品简介\n一句话介绍你的项目或作品。\n\n## 核心亮点\n- 特性 1：\n- 特性 2：\n\n## 预览与链接\n- 在线体验：[点击访问](https://example.com)\n- 项目源码：[GitHub](https://github.com)\n\n## 期待反馈\n欢迎留言交流使用体验与改进建议！\n', 40, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00'),
('market',   '闲置交流', 'bi-bag-check',       '例如：[出] 95 新闲置机械键盘，顺丰包邮',                    '## 物品信息\n- **类型**：出售 / 求购\n- **成色**：95 新，无暗病\n- **价格**：¥ XXX（是否包邮）\n- **所在地**：城市\n\n## 物品说明\n简述购买时间、配件清单与使用情况。\n\n## 交易方式\n支持站内私信联系，走正规担保平台交易。\n', 50, 1, '2026-11-27 00:00:00', '2026-11-27 00:00:00');

SET FOREIGN_KEY_CHECKS = 1;
