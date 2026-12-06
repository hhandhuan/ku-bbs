package admin

import (
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/config"
	"kubbsv2/internal/handler/page"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/service"
)

type Handler struct {
	pageH      *page.Handler
	adminSvc   *service.AdminService
	rbacSvc    *service.RBACService
	siteSvc    *service.SiteService
	captchaSvc *service.CaptchaService
	uploadCfg  config.UploadConfig
}

// New 创建并返回管理后台处理器实例。
func New(pageH *page.Handler, adminSvc *service.AdminService, rbacSvc *service.RBACService, siteSvc *service.SiteService, captchaSvc *service.CaptchaService, uploadCfg config.UploadConfig) *Handler {
	return &Handler{
		pageH:      pageH,
		adminSvc:   adminSvc,
		rbacSvc:    rbacSvc,
		siteSvc:    siteSvc,
		captchaSvc: captchaSvc,
		uploadCfg:  uploadCfg,
	}
}

// adminBaseData 构建管理后台页面渲染所需的公共模板上下文数据。
func (h *Handler) adminBaseData(c *gin.Context, title, section string) gin.H {
	data := h.pageH.BaseData(c, title, "admin")
	data["AdminSection"] = section
	data["Perms"] = h.rbacSvc.GetUserPermissions(c.Request.Context(), middleware.CurrentUser(c))
	if h.siteSvc != nil {
		data["PendingReports"] = h.siteSvc.PendingReportCount(c.Request.Context())
	}
	return data
}

// Dashboard 渲染管理后台数据概览页。
func (h *Handler) Dashboard(c *gin.Context) {
	data := h.adminBaseData(c, "管理后台 - 概览", "dashboard")
	data["Dash"] = h.adminSvc.GetDashboard(c.Request.Context())
	c.HTML(http.StatusOK, "admin/dashboard.html", data)
}

// Logs 渲染管理后台操作审计日志页面，支持按模块权限码、关键词与分页检索。
func (h *Handler) Logs(c *gin.Context) {
	kw := c.Query("q")
	permFilter := c.DefaultQuery("perm", "all")
	pageNum, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if pageNum < 1 {
		pageNum = 1
	}
	const pageSize = 25
	logs, total := h.rbacSvc.ListAuditLogsPage(c.Request.Context(), kw, permFilter, pageNum, pageSize)
	totalPages := int(math.Ceil(float64(total) / float64(pageSize)))
	if totalPages < 1 {
		totalPages = 1
	}

	data := h.adminBaseData(c, "管理后台 - 操作日志", "logs")
	data["AdminQuery"] = kw
	data["PermFilter"] = permFilter
	data["Logs"] = logs
	data["TotalLogs"] = total
	data["Page"] = pageNum
	data["TotalPages"] = totalPages
	c.HTML(http.StatusOK, "admin/logs.html", data)
}
