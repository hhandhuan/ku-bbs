package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"kubbsv2/internal/model"
)

const siteConfigCacheKey = "kubbs:site:config"

type SiteConfig struct {
	SiteName          string `json:"site_name"`
	SiteDescription   string `json:"site_description"`
	SiteKeywords      string `json:"site_keywords"`
	SiteSince         string `json:"site_since"`
	SiteAnnouncement  string `json:"site_announcement"`
	AllowRegister     bool   `json:"allow_register"`
	RequireInviteCode bool   `json:"require_invite_code"`
	PostCoins         int    `json:"post_coins"`
	ReplyCoins        int    `json:"reply_coins"`
	CheckinCoins      int    `json:"checkin_coins"`
	Streak7Bonus      int    `json:"streak_7_bonus"`
	SensitiveMode     string `json:"sensitive_mode"`
	SensitiveWords    string `json:"sensitive_words"`
	AvatarUploadCoins int    `json:"avatar_upload_coins"`
	CoverUploadCoins  int    `json:"cover_upload_coins"`
	ThemePalette      string `json:"theme_palette"`
	DefaultTheme      string `json:"default_theme"`
	PageSize          int    `json:"page_size"`
	SiteLogo          string `json:"site_logo"`
	SiteFavicon       string `json:"site_favicon"`
	ICPNumber         string `json:"icp_number"`
	CustomHeadHTML    string `json:"custom_head_html"`
	FooterText        string `json:"footer_text"`
}

// SafePageSize 返回合法的每页主题条数配置，非法值回退为 20。
func (c SiteConfig) SafePageSize() int {
	switch c.PageSize {
	case 10, 15, 20, 30:
		return c.PageSize
	default:
		return 20
	}
}

// normalizeDefaultTheme 规范化默认外观模式，仅允许 dark 或 light。
func normalizeDefaultTheme(t string) string {
	if strings.TrimSpace(t) == "dark" {
		return "dark"
	}
	return "light"
}

// normalizePageSize 规范化分页大小，仅允许预设档位，默认返回 20。
func normalizePageSize(n int) int {
	switch n {
	case 10, 15, 20, 30:
		return n
	default:
		return 20
	}
}

// EffectiveLogo 返回生效的站点 Logo 路径，未配置时回退为默认图标。
func (c SiteConfig) EffectiveLogo() string {
	if strings.TrimSpace(c.SiteLogo) != "" {
		return c.SiteLogo
	}
	return model.DefaultSiteIcons[0].Path
}

// EffectiveFavicon 返回生效的站点 Favicon 路径，未配置时复用站点 Logo。
func (c SiteConfig) EffectiveFavicon() string {
	if strings.TrimSpace(c.SiteFavicon) != "" {
		return c.SiteFavicon
	}
	return c.EffectiveLogo()
}

// sanitizeSiteIconPath 校验并清洗站点图标路径，仅放行站内允许的静态资源目录。
func sanitizeSiteIconPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "/static/icons/") || strings.HasPrefix(p, "/static/uploads/site/") {
		return p
	}
	return ""
}

// normalizeThemePalette 规范化站点配色主题名称，非法值回退为 warm-teal。
func normalizeThemePalette(p string) string {
	switch strings.TrimSpace(p) {
	case "modern-blue", "modern-indigo", "classic", "warm-teal":
		return strings.TrimSpace(p)
	default:
		return "warm-teal"
	}
}

// DefaultSiteConfig 构造包含默认站点信息、经济参数与外观选项的站点配置。
func DefaultSiteConfig(fallbackName string) SiteConfig {
	if fallbackName == "" {
		fallbackName = "KuBBS 社区"
	}
	return SiteConfig{
		SiteName:          fallbackName,
		SiteDescription:   "没有算法信息流，回归按版块与时间线阅读的纯粹中文社区。",
		SiteKeywords:      "社区,论坛,讨论,分享",
		SiteSince:         "Est. 2026",
		AllowRegister:     true,
		PostCoins:         10,
		ReplyCoins:        2,
		CheckinCoins:      5,
		Streak7Bonus:      20,
		SensitiveMode:     "block",
		AvatarUploadCoins: 20,
		CoverUploadCoins:  30,
		ThemePalette:      "warm-teal",
		DefaultTheme:      "light",
		PageSize:          20,
		FooterText:        "KuBBS · 回归纯粹交流的中文社区",
	}
}

type SiteService struct {
	db           *gorm.DB
	rdb          *redis.Client
	rbac         *RBACService
	fallbackName string
}

// NewSiteService 创建站点配置、举报处理、等级与友链管理服务实例。
func NewSiteService(db *gorm.DB, rdb *redis.Client, rbac *RBACService, fallbackName string) *SiteService {
	return &SiteService{
		db:           db,
		rdb:          rdb,
		rbac:         rbac,
		fallbackName: fallbackName,
	}
}

// GetConfig 读取当前站点配置，优先命中 Redis 缓存，未命中时从数据库合并默认值并回填缓存。
func (s *SiteService) GetConfig(ctx context.Context) SiteConfig {
	cfg := DefaultSiteConfig(s.fallbackName)
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, siteConfigCacheKey).Bytes(); err == nil {
			if json.Unmarshal(raw, &cfg) == nil && cfg.SiteName != "" {
				return cfg
			}
		}
	}

	var rows []model.SiteSetting
	if s.db != nil {
		_ = s.db.WithContext(ctx).Find(&rows).Error
	}
	m := make(map[string]string, len(rows))
	for _, r := range rows {
		m[r.KeyName] = r.Val
	}
	if v := strings.TrimSpace(m["site_name"]); v != "" {
		cfg.SiteName = v
	}
	if v, ok := m["site_description"]; ok {
		cfg.SiteDescription = strings.TrimSpace(v)
	}
	if v, ok := m["site_keywords"]; ok {
		cfg.SiteKeywords = strings.TrimSpace(v)
	}
	if v, ok := m["site_since"]; ok {
		cfg.SiteSince = strings.TrimSpace(v)
	}
	cfg.SiteAnnouncement = strings.TrimSpace(m["site_announcement"])
	if v, ok := m["allow_register"]; ok {
		cfg.AllowRegister = v != "0" && !strings.EqualFold(v, "false")
	}
	cfg.RequireInviteCode = m["require_invite_code"] == "1" || strings.EqualFold(m["require_invite_code"], "true")
	if v, err := strconv.Atoi(m["post_coins"]); err == nil && v >= 0 && v <= 500 {
		cfg.PostCoins = v
	}
	if v, err := strconv.Atoi(m["reply_coins"]); err == nil && v >= 0 && v <= 200 {
		cfg.ReplyCoins = v
	}
	if v, err := strconv.Atoi(m["checkin_coins"]); err == nil && v >= 0 && v <= 200 {
		cfg.CheckinCoins = v
	}
	if v, err := strconv.Atoi(m["streak_7_bonus"]); err == nil && v >= 0 && v <= 500 {
		cfg.Streak7Bonus = v
	}
	if m["sensitive_mode"] == "mask" {
		cfg.SensitiveMode = "mask"
	} else {
		cfg.SensitiveMode = "block"
	}
	cfg.SensitiveWords = m["sensitive_words"]
	if v, err := strconv.Atoi(m["avatar_upload_coins"]); err == nil && v >= 0 && v <= 5000 {
		cfg.AvatarUploadCoins = v
	}
	if v, err := strconv.Atoi(m["cover_upload_coins"]); err == nil && v >= 0 && v <= 5000 {
		cfg.CoverUploadCoins = v
	}
	if v, ok := m["theme_palette"]; ok {
		cfg.ThemePalette = normalizeThemePalette(v)
	}
	if v, ok := m["default_theme"]; ok {
		cfg.DefaultTheme = normalizeDefaultTheme(v)
	}
	if v, err := strconv.Atoi(m["page_size"]); err == nil {
		cfg.PageSize = normalizePageSize(v)
	}
	if v, ok := m["site_logo"]; ok {
		cfg.SiteLogo = sanitizeSiteIconPath(v)
	}
	if v, ok := m["site_favicon"]; ok {
		cfg.SiteFavicon = sanitizeSiteIconPath(v)
	}
	if v, ok := m["icp_number"]; ok {
		cfg.ICPNumber = strings.TrimSpace(v)
	}
	if v, ok := m["custom_head_html"]; ok {
		cfg.CustomHeadHTML = strings.TrimSpace(v)
	}
	if v, ok := m["footer_text"]; ok {
		cfg.FooterText = strings.TrimSpace(v)
	}

	if s.rdb != nil {
		if data, err := json.Marshal(cfg); err == nil {
			_ = s.rdb.Set(ctx, siteConfigCacheKey, data, 10*time.Minute).Err()
		}
	}
	return cfg
}

// SaveConfig 校验并在事务内持久化完整站点配置，随后清除配置缓存并记录审计日志。
func (s *SiteService) SaveConfig(ctx context.Context, operator *model.User, cfg SiteConfig, ip string) error {
	cfg.SiteName = strings.TrimSpace(cfg.SiteName)
	if cfg.SiteName == "" {
		return fmt.Errorf("%w: 站点名称不能为空", ErrInvalidInput)
	}
	if cfg.PostCoins < 0 || cfg.PostCoins > 500 || cfg.ReplyCoins < 0 || cfg.ReplyCoins > 200 ||
		cfg.CheckinCoins < 0 || cfg.CheckinCoins > 200 || cfg.Streak7Bonus < 0 || cfg.Streak7Bonus > 500 ||
		cfg.AvatarUploadCoins < 0 || cfg.AvatarUploadCoins > 5000 ||
		cfg.CoverUploadCoins < 0 || cfg.CoverUploadCoins > 5000 {
		return fmt.Errorf("%w: 铜币配置超出合理范围", ErrInvalidInput)
	}
	if cfg.SensitiveMode != "mask" {
		cfg.SensitiveMode = "block"
	}
	cfg.SiteAnnouncement = strings.TrimSpace(strings.ReplaceAll(cfg.SiteAnnouncement, "\r\n", "\n"))
	cfg.SensitiveWords = strings.TrimSpace(strings.ReplaceAll(cfg.SensitiveWords, "\r\n", "\n"))
	cfg.FooterText = strings.TrimSpace(cfg.FooterText)

	allowRegVal := "0"
	if cfg.AllowRegister {
		allowRegVal = "1"
	}
	invVal := "0"
	if cfg.RequireInviteCode {
		invVal = "1"
	}
	pairs := map[string]string{
		"site_name":           cfg.SiteName,
		"site_description":    strings.TrimSpace(cfg.SiteDescription),
		"site_keywords":       strings.TrimSpace(cfg.SiteKeywords),
		"site_since":          strings.TrimSpace(cfg.SiteSince),
		"site_announcement":   cfg.SiteAnnouncement,
		"allow_register":      allowRegVal,
		"require_invite_code": invVal,
		"post_coins":          strconv.Itoa(cfg.PostCoins),
		"reply_coins":         strconv.Itoa(cfg.ReplyCoins),
		"checkin_coins":       strconv.Itoa(cfg.CheckinCoins),
		"streak_7_bonus":      strconv.Itoa(cfg.Streak7Bonus),
		"sensitive_mode":      cfg.SensitiveMode,
		"sensitive_words":     cfg.SensitiveWords,
		"avatar_upload_coins": strconv.Itoa(cfg.AvatarUploadCoins),
		"cover_upload_coins":  strconv.Itoa(cfg.CoverUploadCoins),
		"theme_palette":       normalizeThemePalette(cfg.ThemePalette),
		"default_theme":       normalizeDefaultTheme(cfg.DefaultTheme),
		"page_size":           strconv.Itoa(normalizePageSize(cfg.PageSize)),
		"site_logo":           sanitizeSiteIconPath(cfg.SiteLogo),
		"site_favicon":        sanitizeSiteIconPath(cfg.SiteFavicon),
		"icp_number":          strings.TrimSpace(cfg.ICPNumber),
		"custom_head_html":    strings.TrimSpace(cfg.CustomHeadHTML),
		"footer_text":         cfg.FooterText,
	}

	now := time.Now()
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for k, v := range pairs {
			row := model.SiteSetting{KeyName: k, Val: v, UpdatedAt: now}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "key_name"}},
				DoUpdates: clause.AssignmentColumns([]string{"val", "updated_at"}),
			}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, siteConfigCacheKey).Err()
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "site.settings.update", "site", nil,
			fmt.Sprintf("更新站点设置（邀请码注册:%v 发帖+%d 回复+%d 签到+%d 风控:%s）",
				cfg.RequireInviteCode, cfg.PostCoins, cfg.ReplyCoins, cfg.CheckinCoins, cfg.SensitiveMode), ip)
	}
	return nil
}

// SaveSiteSettings 在保留安全风控配置的前提下更新站点基础信息、铜币规则与外观设置。
func (s *SiteService) SaveSiteSettings(ctx context.Context, operator *model.User, cfg SiteConfig, ip string) error {
	cur := s.GetConfig(ctx)
	cur.SiteName = cfg.SiteName
	cur.SiteDescription = cfg.SiteDescription
	cur.SiteKeywords = cfg.SiteKeywords
	cur.SiteSince = cfg.SiteSince
	cur.SiteAnnouncement = cfg.SiteAnnouncement
	cur.PostCoins = cfg.PostCoins
	cur.ReplyCoins = cfg.ReplyCoins
	cur.CheckinCoins = cfg.CheckinCoins
	cur.Streak7Bonus = cfg.Streak7Bonus
	cur.AvatarUploadCoins = cfg.AvatarUploadCoins
	cur.CoverUploadCoins = cfg.CoverUploadCoins
	cur.ThemePalette = normalizeThemePalette(cfg.ThemePalette)
	cur.DefaultTheme = normalizeDefaultTheme(cfg.DefaultTheme)
	cur.PageSize = normalizePageSize(cfg.PageSize)
	cur.SiteLogo = sanitizeSiteIconPath(cfg.SiteLogo)
	cur.SiteFavicon = sanitizeSiteIconPath(cfg.SiteFavicon)
	cur.ICPNumber = cfg.ICPNumber
	cur.CustomHeadHTML = cfg.CustomHeadHTML
	cur.FooterText = cfg.FooterText
	return s.SaveConfig(ctx, operator, cur, ip)
}

// SaveSecuritySettings 更新注册开关、邀请码策略及敏感词过滤模式与词库配置。
func (s *SiteService) SaveSecuritySettings(ctx context.Context, operator *model.User, allowRegister, requireInvite bool, sensitiveMode, sensitiveWords, ip string) error {
	cur := s.GetConfig(ctx)
	cur.AllowRegister = allowRegister
	cur.RequireInviteCode = requireInvite
	cur.SensitiveMode = sensitiveMode
	cur.SensitiveWords = sensitiveWords
	return s.SaveConfig(ctx, operator, cur, ip)
}

// FilterSensitive 依据当前站点敏感词配置对文本执行拦截校验或脱敏替换。
func (s *SiteService) FilterSensitive(ctx context.Context, text string) (string, error) {
	if s == nil || strings.TrimSpace(text) == "" {
		return text, nil
	}
	cfg := s.GetConfig(ctx)
	return applySensitiveFilter(text, cfg.SensitiveWords, cfg.SensitiveMode)
}

// applySensitiveFilter 解析敏感词列表并按拦截或掩码模式对文本执行大小写不敏感匹配处理。
func applySensitiveFilter(text, wordsRaw, mode string) (string, error) {
	lines := strings.Split(strings.ReplaceAll(wordsRaw, "\r\n", "\n"), "\n")
	words := make([]string, 0, len(lines))
	for _, line := range lines {
		for _, part := range strings.Split(line, ",") {
			w := strings.TrimSpace(part)
			if w != "" {
				words = append(words, w)
			}
		}
	}
	if len(words) == 0 {
		return text, nil
	}

	result := text
	for _, w := range words {
		re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(w))
		if err != nil || !re.MatchString(result) {
			continue
		}
		if mode != "mask" {
			return "", fmt.Errorf("%w: 内容包含社区敏感词，请修改后再提交", ErrInvalidInput)
		}
		mask := strings.Repeat("*", len([]rune(w)))
		result = re.ReplaceAllString(result, mask)
	}
	return result, nil
}

// ---------- Content Reports ----------

// CreateReport 校验举报目标存在性与防重规则后提交一条内容举报记录。
func (s *SiteService) CreateReport(ctx context.Context, reporterID uint64, targetType string, targetID uint64, reason, detail string) error {
	if targetType != "thread" && targetType != "reply" {
		return fmt.Errorf("%w: 无效的举报类型", ErrInvalidInput)
	}
	reason = strings.TrimSpace(reason)
	detail = strings.TrimSpace(detail)
	if reason == "" {
		return fmt.Errorf("%w: 请选择举报原因", ErrInvalidInput)
	}
	if len([]rune(detail)) > 300 {
		detail = string([]rune(detail)[:300])
	}

	// Verify target exists
	if targetType == "thread" {
		var cnt int64
		_ = s.db.WithContext(ctx).Model(&model.Thread{}).Where("id = ? AND deleted_at IS NULL", targetID).Count(&cnt).Error
		if cnt == 0 {
			return ErrNotFound
		}
	} else {
		var cnt int64
		_ = s.db.WithContext(ctx).Model(&model.Reply{}).Where("id = ? AND deleted_at IS NULL", targetID).Count(&cnt).Error
		if cnt == 0 {
			return ErrNotFound
		}
	}

	// Prevent duplicate pending report by the same user
	var dup int64
	_ = s.db.WithContext(ctx).Model(&model.Report{}).
		Where("reporter_id = ? AND target_type = ? AND target_id = ? AND status = 0", reporterID, targetType, targetID).
		Count(&dup).Error
	if dup > 0 {
		return fmt.Errorf("%w: 你已举报过该内容，请耐心等待版主处理", ErrConflict)
	}

	return s.db.WithContext(ctx).Create(&model.Report{
		ReporterID: reporterID,
		TargetType: targetType,
		TargetID:   targetID,
		Reason:     reason,
		Detail:     detail,
		Status:     0,
		CreatedAt:  time.Now(),
	}).Error
}

// PendingReportCount 统计当前待处理的内容举报数量。
func (s *SiteService) PendingReportCount(ctx context.Context) int64 {
	var cnt int64
	if s.db != nil {
		_ = s.db.WithContext(ctx).Model(&model.Report{}).Where("status = 0").Count(&cnt).Error
	}
	return cnt
}

// ListReports 按处理状态查询最近举报记录，并补全被举报主题或回复的摘要与跳转链接。
func (s *SiteService) ListReports(ctx context.Context, statusFilter string) []model.Report {
	q := s.db.WithContext(ctx).Preload("Reporter").Order("status ASC, id DESC").Limit(100)
	switch statusFilter {
	case "pending":
		q = q.Where("status = 0")
	case "handled":
		q = q.Where("status <> 0")
	}
	var list []model.Report
	_ = q.Find(&list).Error

	for i := range list {
		if list[i].TargetType == "thread" {
			var t model.Thread
			if err := s.db.WithContext(ctx).Select("id, title, deleted_at").First(&t, list[i].TargetID).Error; err == nil {
				list[i].TargetSummary = t.Title
				if t.DeletedAt != nil {
					list[i].TargetSummary += "（已删除）"
				}
				list[i].TargetLink = fmt.Sprintf("/t/%d", t.ID)
			} else {
				list[i].TargetSummary = fmt.Sprintf("主题 #%d", list[i].TargetID)
			}
		} else {
			var r model.Reply
			if err := s.db.WithContext(ctx).Select("id, thread_id, floor_num, content_md, deleted_at").First(&r, list[i].TargetID).Error; err == nil {
				runes := []rune(strings.ReplaceAll(r.ContentMD, "\n", " "))
				if len(runes) > 60 {
					runes = append(runes[:60], []rune("...")...)
				}
				list[i].TargetSummary = fmt.Sprintf("#%d楼：%s", r.FloorNum, string(runes))
				if r.DeletedAt != nil {
					list[i].TargetSummary += "（已删除）"
				}
				list[i].TargetLink = fmt.Sprintf("/t/%d?floor=%d#floor-%d", r.ThreadID, r.FloorNum, r.FloorNum)
			} else {
				list[i].TargetSummary = fmt.Sprintf("回复 #%d", list[i].TargetID)
			}
		}
	}
	return list
}

// ResolveReport 在事务内处理内容举报（下架目标或驳回），向举报人发送系统通知并记录审计日志。
func (s *SiteService) ResolveReport(ctx context.Context, operator *model.User, reportID uint64, action, note, ip string) error {
	if action != "delete_target" && action != "reject" {
		return fmt.Errorf("%w: 无效的处理动作", ErrInvalidInput)
	}
	note = strings.TrimSpace(note)
	now := time.Now()

	var reporterID uint64
	var notifyTitle, notifyContent string

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rep model.Report
		if err := tx.First(&rep, reportID).Error; err != nil {
			return ErrNotFound
		}
		if rep.Status != 0 {
			return fmt.Errorf("%w: 该举报已被处理过", ErrConflict)
		}
		reporterID = rep.ReporterID

		var newStatus int8 = 2
		if action == "delete_target" {
			newStatus = 1
			if rep.TargetType == "thread" {
				var t model.Thread
				if err := tx.Where("id = ? AND deleted_at IS NULL", rep.TargetID).First(&t).Error; err == nil {
					_ = tx.Model(&model.Thread{}).Where("id = ?", t.ID).Updates(map[string]any{
						"deleted_at": now,
						"updated_at": now,
					}).Error
					_ = tx.Model(&model.Board{}).Where("id = ? AND topics_count > 0", t.BoardID).
						UpdateColumn("topics_count", gorm.Expr("topics_count - 1")).Error
				}
			} else {
				var r model.Reply
				if err := tx.Where("id = ? AND deleted_at IS NULL", rep.TargetID).First(&r).Error; err == nil {
					_ = tx.Model(&model.Reply{}).Where("id = ?", r.ID).Updates(map[string]any{
						"deleted_at": now,
						"updated_at": now,
					}).Error
					_ = tx.Model(&model.Thread{}).Where("id = ? AND replies_count > 0", r.ThreadID).
						UpdateColumn("replies_count", gorm.Expr("replies_count - 1")).Error
				}
			}
			notifyTitle = "你提交的内容举报已核实并处理"
			notifyContent = fmt.Sprintf("感谢你协助维护社区环境！举报原因：%s。\n处理结果：版主已下架违规内容。", rep.Reason)
		} else {
			notifyTitle = "你提交的内容举报已审核完成"
			notifyContent = fmt.Sprintf("举报原因：%s。\n处理结果：经版主核查暂未构成违规，已结案。", rep.Reason)
		}
		if note != "" {
			notifyContent += "\n版主备注：" + note
		}

		if err := tx.Model(&model.Report{}).Where("id = ?", rep.ID).Updates(map[string]any{
			"status":      newStatus,
			"handler_id":  operator.ID,
			"handle_note": note,
			"handled_at":  now,
		}).Error; err != nil {
			return err
		}

		return tx.Create(&model.Notification{
			UserID:    rep.ReporterID,
			ActorID:   &operator.ID,
			Type:      "system",
			Title:     notifyTitle,
			Content:   notifyContent,
			Link:      "",
			IsRead:    false,
			CreatedAt: now,
		}).Error
	})
	if err != nil {
		return err
	}

	invalidateUnreadCache(ctx, s.rdb, reporterID)
	if action == "delete_target" && s.rdb != nil {
		_ = s.rdb.Del(ctx, "kubbs:cache:stats").Err()
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminThreadsManage, "report."+action, "report", &reportID,
			fmt.Sprintf("处理举报 #%d (%s) 备注:%s", reportID, action, note), ip)
	}
	return nil
}

// ---------- Custom Avatar Upload (Coin-gated with Level Discount, Immediate Apply) ----------

// SubmitCustomAvatar 在事务内按用户等级折扣扣除铜币并立即应用新的自定义头像。
func (s *SiteService) SubmitCustomAvatar(ctx context.Context, userID uint64, avatarURL string) (coinsSpent int, balance uint, err error) {
	baseCost := s.GetConfig(ctx).AvatarUploadCoins
	now := time.Now()

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u model.User
		if err := tx.Select("coins, reputation").First(&u, userID).Error; err != nil {
			return err
		}
		lv := model.LevelForReputation(u.Reputation)
		cost := model.EffectiveUploadCost(baseCost, lv.AvatarDiscount)

		if cost > 0 {
			reason := "上传自定义头像消耗铜币"
			if cost < baseCost {
				reason = fmt.Sprintf("上传自定义头像（LV%d 折扣价）", lv.Level)
			}
			var txErr error
			balance, txErr = adjustCoinsTx(tx, userID, -cost, "avatar_upload", nil, reason, now)
			if txErr != nil {
				return txErr
			}
			coinsSpent = cost
		} else {
			balance = u.Coins
		}

		return tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"avatar":     avatarURL,
			"updated_at": now,
		}).Error
	})
	return
}

// ---------- Custom Profile Cover Upload (Coin-gated with Level Discount, Immediate Apply) ----------

// SubmitCustomCover 在事务内按用户等级折扣扣除铜币并立即应用新的个人主页封面与纵向位置。
func (s *SiteService) SubmitCustomCover(ctx context.Context, userID uint64, coverURL string, posY int) (coinsSpent int, balance uint, err error) {
	if posY < 0 {
		posY = 0
	} else if posY > 100 {
		posY = 100
	}
	baseCost := s.GetConfig(ctx).CoverUploadCoins
	now := time.Now()

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u model.User
		if err := tx.Select("coins, reputation").First(&u, userID).Error; err != nil {
			return err
		}
		lv := model.LevelForReputation(u.Reputation)
		cost := model.EffectiveUploadCost(baseCost, lv.CoverDiscount)

		if cost > 0 {
			reason := "上传自定义主页封面消耗铜币"
			if cost < baseCost {
				reason = fmt.Sprintf("上传自定义主页封面（LV%d 折扣价）", lv.Level)
			}
			var txErr error
			balance, txErr = adjustCoinsTx(tx, userID, -cost, "cover_upload", nil, reason, now)
			if txErr != nil {
				return txErr
			}
			coinsSpent = cost
		} else {
			balance = u.Coins
		}

		return tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"cover":       coverURL,
			"cover_pos_y": posY,
			"updated_at":  now,
		}).Error
	})
	return
}

// ---------- User Levels Configuration ----------

// EnsureDefaultLevels 在等级表为空时初始化默认用户等级配置，并刷新内存中的生效等级列表。
func (s *SiteService) EnsureDefaultLevels(ctx context.Context) {
	if s.db == nil {
		return
	}
	var count int64
	if err := s.db.WithContext(ctx).Model(&model.UserLevel{}).Count(&count).Error; err != nil {
		return
	}
	if count == 0 {
		now := time.Now()
		defaults := model.DefaultUserLevels()
		for i := range defaults {
			defaults[i].UpdatedAt = now
			_ = s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&defaults[i]).Error
		}
	}
	levels := s.ListLevels(ctx)
	if len(levels) > 0 {
		model.SetActiveLevels(levels)
	}
}

// ListLevels 按等级升序查询所有用户等级配置，数据库为空时返回内置默认值。
func (s *SiteService) ListLevels(ctx context.Context) []model.UserLevel {
	var levels []model.UserLevel
	if s.db != nil {
		_ = s.db.WithContext(ctx).Order("level ASC").Find(&levels).Error
	}
	if len(levels) == 0 {
		return model.DefaultUserLevels()
	}
	return levels
}

// SaveLevel 校验并保存指定等级的威望门槛与权益配置，同步刷新生效等级缓存并记录审计日志。
func (s *SiteService) SaveLevel(ctx context.Context, operator *model.User, lv model.UserLevel, ip string) error {
	if lv.Level < 1 || lv.Level > 8 {
		return fmt.Errorf("%w: 等级编号需在 1~8 之间", ErrInvalidInput)
	}
	lv.Name = strings.TrimSpace(lv.Name)
	if lv.Name == "" || len([]rune(lv.Name)) > 16 {
		return fmt.Errorf("%w: 等级称号需为 1~16 字", ErrInvalidInput)
	}
	if lv.Level == 1 {
		lv.MinReputation = 0
	}
	if lv.AvatarDiscount < 0 || lv.AvatarDiscount > 100 || lv.CoverDiscount < 0 || lv.CoverDiscount > 100 {
		return fmt.Errorf("%w: 折扣百分比需在 0~100 之间", ErrInvalidInput)
	}
	if lv.CheckinBonusCoins < 0 || lv.CheckinBonusCoins > 200 {
		return fmt.Errorf("%w: 签到额外加币需在 0~200 之间", ErrInvalidInput)
	}
	validTone := false
	for _, t := range model.LevelTones {
		if t.Tone == lv.Tone {
			validTone = true
			break
		}
	}
	if !validTone {
		lv.Tone = "lv-slate"
	}

	lv.UpdatedAt = time.Now()
	if err := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "level"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"name", "min_reputation", "tone", "avatar_discount", "cover_discount", "checkin_bonus_coins", "updated_at",
		}),
	}).Create(&lv).Error; err != nil {
		return err
	}

	model.SetActiveLevels(s.ListLevels(ctx))
	if s.rbac != nil {
		id := uint64(lv.Level)
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "user_level.save", "user_level", &id,
			fmt.Sprintf("更新等级 LV%d「%s」（威望≥%d 头像%d%% 封面%d%% 签到+%d币）",
				lv.Level, lv.Name, lv.MinReputation, lv.AvatarDiscount, lv.CoverDiscount, lv.CheckinBonusCoins), ip)
	}
	return nil
}

// ---------- Friend Links ----------

const friendLinksCacheKey = "kubbs:friend_links"

// ListActiveFriendLinks 查询已启用的友情链接列表，优先读取并回填 Redis 缓存。
func (s *SiteService) ListActiveFriendLinks(ctx context.Context) []model.FriendLink {
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, friendLinksCacheKey).Bytes(); err == nil {
			var cached []model.FriendLink
			if json.Unmarshal(raw, &cached) == nil {
				return cached
			}
		}
	}
	var links []model.FriendLink
	if s.db != nil {
		_ = s.db.WithContext(ctx).Where("is_active = 1").Order("sort_order ASC, id ASC").Find(&links).Error
	}
	if s.rdb != nil {
		if data, err := json.Marshal(links); err == nil {
			_ = s.rdb.Set(ctx, friendLinksCacheKey, data, 10*time.Minute).Err()
		}
	}
	return links
}

// ListAllFriendLinks 按排序权重和 ID 升序查询全部友情链接用于后台管理。
func (s *SiteService) ListAllFriendLinks(ctx context.Context) []model.FriendLink {
	var links []model.FriendLink
	_ = s.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&links).Error
	return links
}

// SaveFriendLink 校验并新增或更新友情链接，同时清除友链缓存并记录审计日志。
func (s *SiteService) SaveFriendLink(ctx context.Context, operator *model.User, id uint64, name, rawURL, desc string, sortOrder int, isActive bool, ip string) error {
	name = strings.TrimSpace(name)
	rawURL = strings.TrimSpace(rawURL)
	desc = strings.TrimSpace(desc)
	if name == "" || rawURL == "" {
		return fmt.Errorf("%w: 友链名称和链接地址不能为空", ErrInvalidInput)
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return fmt.Errorf("%w: 友链地址必须以 http:// 或 https:// 开头", ErrInvalidInput)
	}
	now := time.Now()
	if id == 0 {
		fl := model.FriendLink{
			Name:        name,
			URL:         rawURL,
			Description: desc,
			SortOrder:   sortOrder,
			IsActive:    isActive,
			CreatedAt:   now,
		}
		if err := s.db.WithContext(ctx).Create(&fl).Error; err != nil {
			return err
		}
		id = fl.ID
	} else {
		if err := s.db.WithContext(ctx).Model(&model.FriendLink{}).Where("id = ?", id).Updates(map[string]any{
			"name":        name,
			"url":         rawURL,
			"description": desc,
			"sort_order":  sortOrder,
			"is_active":   isActive,
		}).Error; err != nil {
			return err
		}
	}
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, friendLinksCacheKey).Err()
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "friend_link.save", "friend_link", &id,
			fmt.Sprintf("保存友情链接「%s」(%s)", name, rawURL), ip)
	}
	return nil
}

// DeleteFriendLink 删除指定友情链接，清除友链缓存并记录审计日志。
func (s *SiteService) DeleteFriendLink(ctx context.Context, operator *model.User, id uint64, ip string) error {
	var fl model.FriendLink
	if err := s.db.WithContext(ctx).First(&fl, id).Error; err != nil {
		return ErrNotFound
	}
	if err := s.db.WithContext(ctx).Delete(&fl).Error; err != nil {
		return err
	}
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, friendLinksCacheKey).Err()
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "friend_link.delete", "friend_link", &id,
			fmt.Sprintf("删除友情链接「%s」", fl.Name), ip)
	}
	return nil
}

// ---------- Post Templates ----------

const postTemplatesCacheKey = "kubbs:post_templates"

// ListActivePostTemplates 查询已启用的发帖参考模板列表，优先读取并回填 Redis 缓存。
func (s *SiteService) ListActivePostTemplates(ctx context.Context) []model.PostTemplate {
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, postTemplatesCacheKey).Bytes(); err == nil {
			var cached []model.PostTemplate
			if json.Unmarshal(raw, &cached) == nil {
				return cached
			}
		}
	}
	var list []model.PostTemplate
	if s.db != nil {
		_ = s.db.WithContext(ctx).Where("is_active = 1").Order("sort_order ASC, id ASC").Find(&list).Error
	}
	if s.rdb != nil {
		if data, err := json.Marshal(list); err == nil {
			_ = s.rdb.Set(ctx, postTemplatesCacheKey, data, 10*time.Minute).Err()
		}
	}
	return list
}

// ListAllPostTemplates 按排序权重和 ID 升序查询全部发帖模板用于后台管理。
func (s *SiteService) ListAllPostTemplates(ctx context.Context) []model.PostTemplate {
	var list []model.PostTemplate
	_ = s.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&list).Error
	return list
}

// SavePostTemplate 校验并新增或更新发帖参考模板，同时清除缓存并记录审计日志。
func (s *SiteService) SavePostTemplate(ctx context.Context, operator *model.User, id uint64, code, name, icon, titleHint, contentMD string, sortOrder int, isActive bool, ip string) error {
	code = strings.ToLower(strings.TrimSpace(code))
	name = strings.TrimSpace(name)
	icon = strings.TrimSpace(icon)
	titleHint = strings.TrimSpace(titleHint)
	contentMD = strings.TrimSpace(contentMD)
	if name == "" || contentMD == "" {
		return fmt.Errorf("%w: 模板名称和正文内容不能为空", ErrInvalidInput)
	}
	if icon == "" || !strings.HasPrefix(icon, "bi-") {
		icon = "bi-file-earmark-text"
	}
	if sortOrder <= 0 {
		sortOrder = 100
	}
	now := time.Now()
	if id == 0 {
		if code == "" {
			code = fmt.Sprintf("tpl-%d", now.Unix()%100000)
		}
		var dup int64
		_ = s.db.WithContext(ctx).Model(&model.PostTemplate{}).Where("code = ?", code).Count(&dup).Error
		if dup > 0 {
			return fmt.Errorf("%w: 模板标识 %s 已存在", ErrConflict, code)
		}
		tpl := model.PostTemplate{
			Code:      code,
			Name:      name,
			Icon:      icon,
			TitleHint: titleHint,
			ContentMD: contentMD + "\n",
			SortOrder: sortOrder,
			IsActive:  isActive,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := s.db.WithContext(ctx).Create(&tpl).Error; err != nil {
			return err
		}
		id = tpl.ID
	} else {
		if err := s.db.WithContext(ctx).Model(&model.PostTemplate{}).Where("id = ?", id).Updates(map[string]any{
			"name":       name,
			"icon":       icon,
			"title_hint": titleHint,
			"content_md": contentMD + "\n",
			"sort_order": sortOrder,
			"is_active":  isActive,
			"updated_at": now,
		}).Error; err != nil {
			return err
		}
	}
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, postTemplatesCacheKey).Err()
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminThreadsManage, "post_template.save", "post_template", &id,
			fmt.Sprintf("保存发帖模板「%s」(%s)", name, code), ip)
	}
	return nil
}

// DeletePostTemplate 删除指定发帖参考模板，清除缓存并记录审计日志。
func (s *SiteService) DeletePostTemplate(ctx context.Context, operator *model.User, id uint64, ip string) error {
	var tpl model.PostTemplate
	if err := s.db.WithContext(ctx).First(&tpl, id).Error; err != nil {
		return ErrNotFound
	}
	if err := s.db.WithContext(ctx).Delete(&tpl).Error; err != nil {
		return err
	}
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, postTemplatesCacheKey).Err()
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminThreadsManage, "post_template.delete", "post_template", &id,
			fmt.Sprintf("删除发帖模板「%s」", tpl.Name), ip)
	}
	return nil
}

// ---------- Achievements Management ----------

// EnsureDefaultAchievements 确保默认 8 项荣誉成就已写入数据库并同步至内存缓存。
func (s *SiteService) EnsureDefaultAchievements(ctx context.Context) {
	if s.db == nil {
		return
	}
	var count int64
	if err := s.db.WithContext(ctx).Model(&model.Achievement{}).Count(&count).Error; err == nil && count == 0 {
		now := time.Now()
		defaults := model.DefaultAchievements()
		for i := range defaults {
			defaults[i].CreatedAt = now
			defaults[i].UpdatedAt = now
		}
		_ = s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&defaults).Error
	}
	s.refreshActiveAchievements(ctx)
}

// refreshActiveAchievements 从数据库加载全部已启用成就并更新内存缓存。
func (s *SiteService) refreshActiveAchievements(ctx context.Context) {
	if s.db == nil {
		return
	}
	var list []model.Achievement
	if err := s.db.WithContext(ctx).Where("is_active = 1").Order("sort_order ASC, id ASC").Find(&list).Error; err == nil && len(list) > 0 {
		model.SetActiveAchievements(list)
	}
}

// ListAllAchievements 按排序权重和 ID 升序查询全部荣誉成就用于后台管理。
func (s *SiteService) ListAllAchievements(ctx context.Context) []model.Achievement {
	var list []model.Achievement
	_ = s.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&list).Error
	return list
}

// SaveAchievement 校验并新增或更新荣誉成就配置，刷新内存缓存并记录审计日志。
func (s *SiteService) SaveAchievement(ctx context.Context, operator *model.User, id uint64, code, name, desc, icon, tone, metric string, threshold uint, sortOrder int, isActive bool, ip string) error {
	code = strings.ToLower(strings.TrimSpace(code))
	name = strings.TrimSpace(name)
	desc = strings.TrimSpace(desc)
	icon = strings.TrimSpace(icon)
	tone = strings.TrimSpace(tone)
	metric = strings.TrimSpace(metric)
	if name == "" {
		return fmt.Errorf("%w: 成就名称不能为空", ErrInvalidInput)
	}
	if icon == "" {
		icon = "/static/medals/medal-patron.svg"
	}
	if tone == "" {
		tone = "medal-gold"
	}
	validMetric := false
	for _, m := range model.AchievementMetrics {
		if m.Code == metric {
			validMetric = true
			break
		}
	}
	if !validMetric {
		metric = "manual"
	}
	if metric != "manual" && threshold == 0 {
		threshold = 1
	}
	if sortOrder <= 0 {
		sortOrder = 100
	}

	now := time.Now()
	if id == 0 {
		if code == "" {
			code = fmt.Sprintf("ach_%d", now.Unix()%100000)
		}
		var dup int64
		_ = s.db.WithContext(ctx).Model(&model.Achievement{}).Where("code = ?", code).Count(&dup).Error
		if dup > 0 {
			return fmt.Errorf("%w: 成就编码 %s 已存在", ErrConflict, code)
		}
		ach := model.Achievement{
			Code:        code,
			Name:        name,
			Description: desc,
			Icon:        icon,
			Tone:        tone,
			Metric:      metric,
			Threshold:   threshold,
			SortOrder:   sortOrder,
			IsActive:    isActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := s.db.WithContext(ctx).Create(&ach).Error; err != nil {
			return err
		}
		id = ach.ID
	} else {
		if err := s.db.WithContext(ctx).Model(&model.Achievement{}).Where("id = ?", id).Updates(map[string]any{
			"name":        name,
			"description": desc,
			"icon":        icon,
			"tone":        tone,
			"metric":      metric,
			"threshold":   threshold,
			"sort_order":  sortOrder,
			"is_active":   isActive,
			"updated_at":  now,
		}).Error; err != nil {
			return err
		}
	}
	s.refreshActiveAchievements(ctx)
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "achievement.save", "achievement", &id,
			fmt.Sprintf("保存荣誉成就「%s」(%s)", name, code), ip)
	}
	return nil
}

// DeleteAchievement 删除指定荣誉成就配置，刷新内存缓存并记录审计日志。
func (s *SiteService) DeleteAchievement(ctx context.Context, operator *model.User, id uint64, ip string) error {
	var ach model.Achievement
	if err := s.db.WithContext(ctx).First(&ach, id).Error; err != nil {
		return ErrNotFound
	}
	if err := s.db.WithContext(ctx).Delete(&ach).Error; err != nil {
		return err
	}
	s.refreshActiveAchievements(ctx)
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "achievement.delete", "achievement", &id,
			fmt.Sprintf("删除荣誉成就「%s」(%s)", ach.Name, ach.Code), ip)
	}
	return nil
}

// SyncBadgeStyles 从 site_settings 读取等级与成就徽章全局样式配置并刷新内存缓存。
func (s *SiteService) SyncBadgeStyles(ctx context.Context) {
	var rows []model.SiteSetting
	_ = s.db.WithContext(ctx).Where("key_name IN ?", []string{"level_badge_style", "achievement_badge_style"}).Find(&rows).Error
	kv := make(map[string]string, len(rows))
	for _, r := range rows {
		kv[r.KeyName] = r.Val
	}
	model.ApplyLevelBadgeConfigJSON(kv["level_badge_style"])
	model.ApplyAchievementBadgeConfigJSON(kv["achievement_badge_style"])
}

// SaveLevelBadgeStyle 持久化等级徽章全局样式配置、刷新内存缓存并记录审计日志。
func (s *SiteService) SaveLevelBadgeStyle(ctx context.Context, operator *model.User, cfg model.LevelBadgeConfig, ip string) error {
	model.SetLevelBadgeConfig(cfg)
	normalized := model.ActiveLevelBadgeConfig()
	raw, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	now := time.Now()
	if err := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key_name"}},
		DoUpdates: clause.Assignments(map[string]any{"val": string(raw), "updated_at": now}),
	}).Create(&model.SiteSetting{KeyName: "level_badge_style", Val: string(raw), UpdatedAt: now}).Error; err != nil {
		return err
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "level_style.update", "site_setting", nil,
			fmt.Sprintf("更新等级徽章全局样式：%s", string(raw)), ip)
	}
	return nil
}

// SaveAchievementBadgeStyle 持久化荣誉成就徽章全局样式配置、刷新内存缓存并记录审计日志。
func (s *SiteService) SaveAchievementBadgeStyle(ctx context.Context, operator *model.User, cfg model.AchievementBadgeConfig, ip string) error {
	model.SetAchievementBadgeConfig(cfg)
	normalized := model.ActiveAchievementBadgeConfig()
	raw, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	now := time.Now()
	if err := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key_name"}},
		DoUpdates: clause.Assignments(map[string]any{"val": string(raw), "updated_at": now}),
	}).Create(&model.SiteSetting{KeyName: "achievement_badge_style", Val: string(raw), UpdatedAt: now}).Error; err != nil {
		return err
	}
	if s.rbac != nil {
		s.rbac.RecordAuditLog(ctx, operator, PermAdminAdsManage, "achievement_style.update", "site_setting", nil,
			fmt.Sprintf("更新荣誉成就徽章全局样式：%s", string(raw)), ip)
	}
	return nil
}
