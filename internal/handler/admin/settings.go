package admin

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/handler"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/model"
	"kubbsv2/internal/service"
)

// Settings 渲染管理后台站点基础设置页面。
func (h *Handler) Settings(c *gin.Context) {
	data := h.adminBaseData(c, "管理后台 - 站点设置", "settings")
	data["DefaultSiteIcons"] = model.DefaultSiteIcons
	c.HTML(http.StatusOK, "admin/settings.html", data)
}

// Security 渲染管理后台安全与风控配置页面。
func (h *Handler) Security(c *gin.Context) {
	data := h.adminBaseData(c, "管理后台 - 安全与风控", "security")
	c.HTML(http.StatusOK, "admin/security.html", data)
}

// APISaveSettings 处理保存站点基础设置的后台接口请求。
func (h *Handler) APISaveSettings(c *gin.Context) {
	var req service.SiteConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.siteSvc.SaveSiteSettings(c.Request.Context(), middleware.CurrentUser(c), req, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APISaveSecurity 处理保存注册策略与敏感词风控配置的后台接口请求。
func (h *Handler) APISaveSecurity(c *gin.Context) {
	var req struct {
		AllowRegister     bool   `json:"allow_register"`
		RequireInviteCode bool   `json:"require_invite_code"`
		SensitiveMode     string `json:"sensitive_mode"`
		SensitiveWords    string `json:"sensitive_words"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.siteSvc.SaveSecuritySettings(c.Request.Context(), middleware.CurrentUser(c),
		req.AllowRegister, req.RequireInviteCode, req.SensitiveMode, req.SensitiveWords, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APIUploadBrandAsset 处理上传站点品牌图标资源的后台接口请求。
func (h *Handler) APIUploadBrandAsset(c *gin.Context) {
	maxKB := h.uploadCfg.MaxBrandKB
	if maxKB <= 0 {
		maxKB = 1024
	}
	uploaded, err := handler.SaveUploadedImage(c, handler.ImageUploadSpec{
		UploadDir:     h.uploadCfg.Dir,
		MaxBytes:      maxKB << 10,
		SubDirs:       []string{"site"},
		AllowSVG:      true,
		AllowICO:      true,
		MissingErrMsg: fmt.Sprintf("请选择要上传的图标文件（不超过 %dKB）", maxKB),
		SizeErrMsg:    fmt.Sprintf("图标文件不能超过 %dKB", maxKB),
		TypeErrMsg:    "仅支持 PNG / SVG / ICO / WebP / JPG 格式图标",
	})
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"url": uploaded.URL})
}
