package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"kubbsv2/internal/model"
)

// ---------- 用户等级与权益配置 ----------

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
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var levels []model.UserLevel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Order("level ASC").Find(&levels).Error; err != nil {
			return err
		}
		for _, other := range levels {
			if (other.Level < lv.Level && other.MinReputation >= lv.MinReputation) || (other.Level > lv.Level && other.MinReputation <= lv.MinReputation) {
				return fmt.Errorf("%w: 威望门槛必须随等级严格递增，请检查 LV%d 的门槛（%d）", ErrInvalidInput, other.Level, other.MinReputation)
			}
		}
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "level"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"name", "min_reputation", "tone", "avatar_discount", "cover_discount", "checkin_bonus_coins", "updated_at",
			}),
		}).Create(&lv).Error
	}); err != nil {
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

// ---------- 社区成就管理 ----------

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
		if err := s.db.WithContext(ctx).Model(&model.Achievement{}).Where("code = ?", code).Count(&dup).Error; err != nil {
			return err
		}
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
	logDBErr("site_growth.badge_styles", s.db.WithContext(ctx).Where("key_name IN ?", []string{"level_badge_style", "achievement_badge_style"}).Find(&rows).Error)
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
