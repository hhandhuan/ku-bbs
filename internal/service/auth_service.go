package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"kubbsv2/internal/model"
)

type AuthService struct {
	db         *gorm.DB
	rdb        *redis.Client
	sessionTTL time.Duration
	siteSvc    *SiteService
}

type sessionPayload struct {
	UserID uint64 `json:"user_id"`
}

// NewAuthService 创建并返回认证与用户资料服务实例。
func NewAuthService(db *gorm.DB, rdb *redis.Client, ttlHours int, siteSvc *SiteService) *AuthService {
	return &AuthService{
		db:         db,
		rdb:        rdb,
		sessionTTL: time.Duration(ttlHours) * time.Hour,
		siteSvc:    siteSvc,
	}
}

// Register 校验注册配置与邀请码，在事务中创建新用户、发放初始铜币并建立登录会话。
func (s *AuthService) Register(ctx context.Context, username, email, password, inviteCode string) (*model.User, string, error) {
	username = strings.TrimSpace(username)
	email = strings.TrimSpace(strings.ToLower(email))
	inviteCode = strings.TrimSpace(strings.ToUpper(inviteCode))
	if len([]rune(username)) < model.UsernameMinRunes || len([]rune(username)) > model.UsernameMaxRunes || len(password) < model.PasswordMinLen {
		return nil, "", fmt.Errorf("%w: 用户名需 %d~%d 字，密码至少 %d 位", ErrInvalidInput, model.UsernameMinRunes, model.UsernameMaxRunes, model.PasswordMinLen)
	}

	siteCfg := DefaultSiteConfig("")
	if s.siteSvc != nil {
		siteCfg = s.siteSvc.GetConfig(ctx)
	}
	if !siteCfg.AllowRegister {
		return nil, "", fmt.Errorf("%w: 当前社区已暂停新用户注册", ErrForbidden)
	}
	requireInvite := siteCfg.RequireInviteCode
	if requireInvite && inviteCode == "" {
		return nil, "", fmt.Errorf("%w: 当前社区已开启邀请码注册，请填写有效邀请码", ErrInvalidInput)
	}

	var exists int64
	if err := s.db.WithContext(ctx).Model(&model.User{}).
		Where("username = ? OR email = ?", username, email).Count(&exists).Error; err != nil {
		return nil, "", err
	}
	if exists > 0 {
		return nil, "", fmt.Errorf("%w: 用户名或邮箱已被占用", ErrConflict)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", err
	}

	now := time.Now()
	defaultAvatar := model.DefaultAvatars[int(now.UnixNano()%int64(len(model.DefaultAvatars)))].Path
	defaultCover := model.DefaultCovers[int(now.UnixNano()%int64(len(model.DefaultCovers)))].Path
	roleTitle := strings.TrimSpace(siteCfg.DefaultRoleTitle)
	if roleTitle == "" {
		roleTitle = "注册会员"
	}
	initCoins := uint(max(0, siteCfg.RegisterCoins))
	initRep := uint(max(0, siteCfg.RegisterReputation))

	user := model.User{
		Username:     username,
		Email:        email,
		PasswordHash: string(hash),
		Avatar:       defaultAvatar,
		Cover:        defaultCover,
		CoverPosY:    model.DefaultCoverPosY,
		RoleTitle:    roleTitle,
		Bio:          siteCfg.DefaultUserBio,
		Signature:    siteCfg.DefaultUserSignature,
		Coins:        initCoins,
		Reputation:   initRep,
		Status:       model.UserStatusNormal,
		LastLoginAt:  &now,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var inv model.InviteCode
		if requireInvite || inviteCode != "" {
			if err := tx.Where("code = ? AND used_by IS NULL", inviteCode).First(&inv).Error; err != nil {
				return fmt.Errorf("%w: 邀请码无效或已被使用", ErrInvalidInput)
			}
		}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		if inv.ID > 0 {
			res := tx.Model(&model.InviteCode{}).Where("id = ? AND used_by IS NULL", inv.ID).Updates(map[string]any{
				"used_by": user.ID,
				"used_at": now,
			})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return fmt.Errorf("%w: 邀请码已被他人抢先使用", ErrConflict)
			}
		}
		if initCoins > 0 {
			return tx.Create(&model.CoinLog{
				UserID:       user.ID,
				Delta:        int(initCoins),
				BalanceAfter: initCoins,
				BizType:      "register",
				Reason:       "新会员注册赠送铜币",
				CreatedAt:    now,
			}).Error
		}
		return nil
	}); err != nil {
		return nil, "", err
	}

	sid, err := s.createSession(ctx, user.ID)
	if err != nil {
		return nil, "", err
	}
	_ = s.rdb.Del(ctx, "kubbs:cache:stats").Err()
	return &user, sid, nil
}

// Login 验证用户名或邮箱与密码，检查账号封禁状态后更新登录时间并创建会话。
func (s *AuthService) Login(ctx context.Context, account, password string) (*model.User, string, error) {
	account = strings.TrimSpace(account)
	var user model.User
	err := s.db.WithContext(ctx).
		Where("username = ? OR email = ?", account, strings.ToLower(account)).
		First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "", fmt.Errorf("%w: 账号或密码错误", ErrInvalidInput)
	}
	if err != nil {
		return nil, "", err
	}
	if user.IsBanned() {
		return nil, "", fmt.Errorf("%w: 账号已被封禁", ErrForbidden)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, "", fmt.Errorf("%w: 账号或密码错误", ErrInvalidInput)
	}

	now := time.Now()
	_ = s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", user.ID).Updates(map[string]any{
		"last_login_at": now,
		"updated_at":    now,
	}).Error

	sid, err := s.createSession(ctx, user.ID)
	if err != nil {
		return nil, "", err
	}
	_ = s.rdb.Del(ctx, "kubbs:cache:stats").Err()
	return &user, sid, nil
}

// Logout 从 Redis 中删除指定会话以注销用户登录状态。
func (s *AuthService) Logout(ctx context.Context, sid string) error {
	if sid == "" || s.rdb == nil {
		return nil
	}
	if raw, err := s.rdb.Get(ctx, "kubbs:sess:"+sid).Bytes(); err == nil {
		var payload sessionPayload
		if json.Unmarshal(raw, &payload) == nil && payload.UserID > 0 {
			_ = s.rdb.SRem(ctx, userSessionsKey(payload.UserID), sid).Err()
		}
	}
	return s.rdb.Del(ctx, "kubbs:sess:"+sid).Err()
}

// GetUserBySession 根据 Redis 会话 ID 查询并加载当前登录用户信息，若账号已被封禁则立即销毁会话。
func (s *AuthService) GetUserBySession(ctx context.Context, sid string) (*model.User, error) {
	if s.rdb == nil || sid == "" {
		return nil, ErrNotFound
	}
	raw, err := s.rdb.Get(ctx, "kubbs:sess:"+sid).Bytes()
	if err != nil {
		return nil, err
	}
	var payload sessionPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	var user model.User
	if err := s.db.WithContext(ctx).First(&user, payload.UserID).Error; err != nil {
		return nil, err
	}
	if user.IsBanned() {
		_ = s.Logout(ctx, sid)
		return nil, fmt.Errorf("%w: 账号已被封禁", ErrForbidden)
	}
	return &user, nil
}

// GetUserByUsername 按用户名查询用户基础信息及其佩戴的勋章。
func (s *AuthService) GetUserByUsername(ctx context.Context, username string) (*model.User, error) {
	var user model.User
	err := s.db.WithContext(ctx).Where("username = ?", username).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &user, err
}

// UpdateProfile 更新用户的个人简介、签名及经过白名单校验的头像地址。
func (s *AuthService) UpdateProfile(ctx context.Context, userID uint64, bio, signature, avatar string) error {
	now := time.Now()
	updates := map[string]any{
		"bio":        strings.TrimSpace(bio),
		"signature":  strings.TrimSpace(signature),
		"updated_at": now,
	}
	avatar = strings.TrimSpace(avatar)
	if avatar != "" {
		valid := false
		for _, a := range model.DefaultAvatars {
			if a.Path == avatar {
				valid = true
				break
			}
		}
		if !valid && strings.HasPrefix(avatar, "/static/uploads/") {
			valid = true
		}
		if !valid {
			return fmt.Errorf("%w: 无效的头像地址", ErrInvalidInput)
		}
		updates["avatar"] = avatar
	}
	return s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).Updates(updates).Error
}

// UpdateCover 校验并更新用户的个人主页封面图及其垂直位置偏移。
func (s *AuthService) UpdateCover(ctx context.Context, userID uint64, cover string, posY int) error {
	cover = strings.TrimSpace(cover)
	if posY < 0 {
		posY = 0
	} else if posY > 100 {
		posY = 100
	}

	var user model.User
	if err := s.db.WithContext(ctx).Select("id, cover").First(&user, userID).Error; err != nil {
		return ErrNotFound
	}

	updates := map[string]any{
		"cover_pos_y": posY,
		"updated_at":  time.Now(),
	}
	if cover != "" {
		valid := false
		for _, c := range model.DefaultCovers {
			if c.Path == cover {
				valid = true
				break
			}
		}
		if !valid && cover == user.Cover && strings.HasPrefix(cover, "/static/uploads/covers/") {
			valid = true
		}
		if !valid {
			return fmt.Errorf("%w: 无效的封面图地址，自定义封面请通过上传入口更换", ErrInvalidInput)
		}
		updates["cover"] = cover
	}
	return s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).Updates(updates).Error
}

// ChangePassword 验证原密码后将用户登录密码更新为新的 bcrypt 哈希值。
func (s *AuthService) ChangePassword(ctx context.Context, userID uint64, oldPwd, newPwd string) error {
	if len(newPwd) < model.PasswordMinLen {
		return fmt.Errorf("%w: 新密码长度不能少于 %d 位", ErrInvalidInput, model.PasswordMinLen)
	}
	if oldPwd == newPwd {
		return fmt.Errorf("%w: 新密码不能与原密码相同", ErrInvalidInput)
	}
	var user model.User
	if err := s.db.WithContext(ctx).First(&user, userID).Error; err != nil {
		return ErrNotFound
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPwd)); err != nil {
		return fmt.Errorf("%w: 原密码不正确", ErrInvalidInput)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPwd), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
		"password_hash": string(hash),
		"updated_at":    time.Now(),
	}).Error
}

// ToggleFollowUser 切换当前用户对目标用户的关注状态，并返回最新关注状态与粉丝总数。
func (s *AuthService) ToggleFollowUser(ctx context.Context, followerID uint64, targetUsername string) (bool, int64, error) {
	target, err := s.GetUserByUsername(ctx, targetUsername)
	if err != nil {
		return false, 0, err
	}
	if target.ID == followerID {
		return false, 0, fmt.Errorf("%w: 不能关注自己", ErrInvalidInput)
	}

	var existing model.UserFollow
	err = s.db.WithContext(ctx).Where("follower_id = ? AND followee_id = ?", followerID, target.ID).First(&existing).Error
	var followed bool
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if err := s.db.WithContext(ctx).Create(&model.UserFollow{
			FollowerID: followerID,
			FolloweeID: target.ID,
			CreatedAt:  time.Now(),
		}).Error; err != nil {
			return false, 0, err
		}
		followed = true
	} else if err == nil {
		if err := s.db.WithContext(ctx).Delete(&existing).Error; err != nil {
			return false, 0, err
		}
		followed = false
	} else {
		return false, 0, err
	}

	var followersCount int64
	_ = s.db.WithContext(ctx).Model(&model.UserFollow{}).Where("followee_id = ?", target.ID).Count(&followersCount).Error
	return followed, followersCount, nil
}

// GetFollowStatus 查询目标用户的粉丝数、关注数以及当前访问者的关注状态。
func (s *AuthService) GetFollowStatus(ctx context.Context, viewerID, targetID uint64) (isFollowing bool, followersCount, followingCount int64) {
	_ = s.db.WithContext(ctx).Model(&model.UserFollow{}).Where("followee_id = ?", targetID).Count(&followersCount).Error
	_ = s.db.WithContext(ctx).Model(&model.UserFollow{}).Where("follower_id = ?", targetID).Count(&followingCount).Error
	if viewerID > 0 && viewerID != targetID {
		var cnt int64
		_ = s.db.WithContext(ctx).Model(&model.UserFollow{}).Where("follower_id = ? AND followee_id = ?", viewerID, targetID).Count(&cnt).Error
		isFollowing = cnt > 0
	}
	return
}

// GetActiveUsers 按社区威望与铜币降序查询活跃用户列表。
func (s *AuthService) GetActiveUsers(ctx context.Context, limit int) ([]model.User, error) {
	var users []model.User
	err := s.db.WithContext(ctx).
		Order("reputation DESC, coins DESC").Limit(limit).Find(&users).Error
	return users, err
}

// UserSuggestion 表示编辑器 @ 提及补全返回的单条候选用户信息。
type UserSuggestion struct {
	Username  string `json:"username"`
	Avatar    string `json:"avatar"`
	RoleTitle string `json:"role_title"`
	Tag       string `json:"tag,omitempty"`
}

// SuggestUsers 按前缀或关键字检索可被 @ 提及的活跃用户，并优先推荐同帖作者与近期参与回复的坛友。
func (s *AuthService) SuggestUsers(ctx context.Context, keyword string, threadID, excludeUserID uint64, limit int) []UserSuggestion {
	if limit <= 0 || limit > 12 {
		limit = 8
	}
	kw := strings.TrimSpace(keyword)
	kwLower := strings.ToLower(kw)

	seen := make(map[uint64]struct{}, limit+2)
	if excludeUserID > 0 {
		seen[excludeUserID] = struct{}{}
	}
	out := make([]UserSuggestion, 0, limit)

	appendUser := func(u model.User, tag string) {
		if len(out) >= limit || u.ID == 0 || u.IsBanned() {
			return
		}
		if _, ok := seen[u.ID]; ok {
			return
		}
		if kwLower != "" && !strings.Contains(strings.ToLower(u.Username), kwLower) {
			return
		}
		seen[u.ID] = struct{}{}
		out = append(out, UserSuggestion{
			Username:  u.Username,
			Avatar:    u.AvatarURL(),
			RoleTitle: u.RoleTitle,
			Tag:       tag,
		})
	}

	if threadID > 0 {
		var thread model.Thread
		if err := s.db.WithContext(ctx).Select("id, user_id").Where("id = ? AND deleted_at IS NULL", threadID).First(&thread).Error; err == nil {
			priorityIDs := []uint64{thread.UserID}
			var replyUserIDs []uint64
			_ = s.db.WithContext(ctx).Model(&model.Reply{}).
				Where("thread_id = ? AND deleted_at IS NULL", threadID).
				Order("id DESC").Limit(30).Pluck("user_id", &replyUserIDs).Error
			priorityIDs = append(priorityIDs, replyUserIDs...)

			var pUsers []model.User
			if err := s.db.WithContext(ctx).
				Select("id, username, avatar, role_title, status").
				Where("id IN ? AND status != ?", priorityIDs, model.UserStatusBanned).
				Find(&pUsers).Error; err == nil {
				uMap := make(map[uint64]model.User, len(pUsers))
				for _, u := range pUsers {
					uMap[u.ID] = u
				}
				for _, uid := range priorityIDs {
					if u, ok := uMap[uid]; ok {
						tag := "本帖坛友"
						if uid == thread.UserID {
							tag = "楼主"
						}
						appendUser(u, tag)
					}
				}
			}
		}
	}

	if len(out) < limit {
		q := s.db.WithContext(ctx).Model(&model.User{}).
			Select("id, username, avatar, role_title, status").
			Where("status != ?", model.UserStatusBanned)
		if len(seen) > 0 {
			exclude := make([]uint64, 0, len(seen))
			for id := range seen {
				exclude = append(exclude, id)
			}
			q = q.Where("id NOT IN ?", exclude)
		}
		if kw != "" {
			escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(kw)
			q = q.Where("username LIKE ?", escaped+"%")
		}
		var more []model.User
		if err := q.Order("reputation DESC, id ASC").Limit(limit - len(out)).Find(&more).Error; err == nil {
			for _, u := range more {
				appendUser(u, "")
			}
		}
	}
	return out
}

// createSession 生成随机令牌并将用户会话信息写入 Redis，同时记录到用户会话集合以便封禁时批量吊销。
func (s *AuthService) createSession(ctx context.Context, userID uint64) (string, error) {
	sid := generateToken(24)
	if s.rdb == nil {
		return sid, nil
	}
	data, _ := json.Marshal(sessionPayload{UserID: userID})
	pipe := s.rdb.Pipeline()
	pipe.Set(ctx, "kubbs:sess:"+sid, data, s.sessionTTL)
	uKey := userSessionsKey(userID)
	pipe.SAdd(ctx, uKey, sid)
	pipe.Expire(ctx, uKey, s.sessionTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		return "", err
	}
	return sid, nil
}
