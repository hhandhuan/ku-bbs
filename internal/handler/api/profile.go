package api

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/handler"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/model"
	"kubbsv2/internal/service"
)

// UpdateProfile 处理更新当前用户个人资料（简介、签名、头像）的 JSON API 请求。
func (h *Handler) UpdateProfile(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		Bio       string `json:"bio"`
		Signature string `json:"signature"`
		Avatar    string `json:"avatar"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.authSvc.UpdateProfile(c.Request.Context(), user.ID, req.Bio, req.Signature, req.Avatar); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// ChangePassword 处理修改当前用户登录密码的 JSON API 请求。
func (h *Handler) ChangePassword(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		OldPassword string `json:"old_password" binding:"required"`
		NewPassword string `json:"new_password" binding:"required,min=6"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	newSID, err := h.authSvc.ChangePassword(c.Request.Context(), user.ID, req.OldPassword, req.NewPassword)
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	if newSID != "" {
		h.setSessionCookie(c, newSID)
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// UploadCustomAvatar 处理上传并提交自定义头像的 JSON API 请求。
func (h *Handler) UploadCustomAvatar(c *gin.Context) {
	user := middleware.CurrentUser(c)
	maxMB := h.uploadCfg.MaxAvatarMB
	if maxMB <= 0 {
		maxMB = 2
	}
	uploaded, err := handler.SaveUploadedImage(c, handler.ImageUploadSpec{
		UploadDir:     h.uploadCfg.Dir,
		MaxBytes:      maxMB << 20,
		SubDirs:       []string{"avatars", time.Now().Format("200601")},
		AllowGIF:      true,
		MissingErrMsg: fmt.Sprintf("请选择要上传的头像图片（不超过 %dMB）", maxMB),
		SizeErrMsg:    fmt.Sprintf("头像图片不能超过 %dMB", maxMB),
		TypeErrMsg:    "头像仅支持 JPG / PNG / GIF / WebP 格式",
	})
	if err != nil {
		handler.JSONErr(c, err)
		return
	}

	spent, balance, err := h.siteSvc.SubmitCustomAvatar(c.Request.Context(), user.ID, uploaded.URL)
	if err != nil {
		if rmErr := os.Remove(uploaded.FullPath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			slog.Warn("cleanup uploaded file failed", "path", uploaded.FullPath, "error", rmErr)
		}
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"avatar_url": uploaded.URL, "coins_spent": spent, "balance": balance})
}

// UpdateCover 处理更新当前用户个人主页封面及位置的 JSON API 请求。
func (h *Handler) UpdateCover(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		Cover     string `json:"cover"`
		CoverPosY int    `json:"cover_pos_y"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.authSvc.UpdateCover(c.Request.Context(), user.ID, req.Cover, req.CoverPosY); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// UploadCustomCover 处理上传并提交自定义个人主页封面的 JSON API 请求。
func (h *Handler) UploadCustomCover(c *gin.Context) {
	user := middleware.CurrentUser(c)
	maxMB := h.uploadCfg.MaxCoverMB
	if maxMB <= 0 {
		maxMB = 5
	}
	uploaded, err := handler.SaveUploadedImage(c, handler.ImageUploadSpec{
		UploadDir:     h.uploadCfg.Dir,
		MaxBytes:      maxMB << 20,
		SubDirs:       []string{"covers", time.Now().Format("200601")},
		AllowGIF:      true,
		MissingErrMsg: fmt.Sprintf("请选择要上传的封面图片（不超过 %dMB）", maxMB),
		SizeErrMsg:    fmt.Sprintf("封面图片不能超过 %dMB", maxMB),
		TypeErrMsg:    "封面仅支持 JPG / PNG / GIF / WebP 格式",
	})
	if err != nil {
		handler.JSONErr(c, err)
		return
	}

	posY := model.DefaultCoverPosY
	if rawPos := strings.TrimSpace(c.PostForm("cover_pos_y")); rawPos != "" {
		if parsed, parseErr := strconv.Atoi(rawPos); parseErr == nil {
			posY = parsed
		}
	}
	if posY < 0 {
		posY = 0
	} else if posY > 100 {
		posY = 100
	}

	spent, balance, err := h.siteSvc.SubmitCustomCover(c.Request.Context(), user.ID, uploaded.URL, posY)
	if err != nil {
		if rmErr := os.Remove(uploaded.FullPath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			slog.Warn("cleanup uploaded file failed", "path", uploaded.FullPath, "error", rmErr)
		}
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"cover_url": uploaded.URL, "cover_pos_y": posY, "coins_spent": spent, "balance": balance})
}

// EquipAchievement 处理佩戴或取消佩戴成就徽章的 JSON API 请求。
func (h *Handler) EquipAchievement(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		Code string `json:"code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.engagementSvc.EquipAchievement(c.Request.Context(), user.ID, req.Code); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// PinProfileThread 处理置顶或取消置顶个人主页展示主题的 JSON API 请求。
func (h *Handler) PinProfileThread(c *gin.Context) {
	user := middleware.CurrentUser(c)
	var req struct {
		ThreadID *uint64 `json:"thread_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.engagementSvc.PinProfileThread(c.Request.Context(), user.ID, req.ThreadID); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}
