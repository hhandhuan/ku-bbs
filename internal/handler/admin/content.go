package admin

import (
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/handler"
	"kubbsv2/internal/middleware"
	"kubbsv2/internal/model"
	"kubbsv2/internal/service"
)

// Threads 渲染管理后台主题管理页面，支持按版块、状态、关键词与分页筛选。
func (h *Handler) Threads(c *gin.Context) {
	ctx := c.Request.Context()
	kw := c.Query("q")
	state := c.DefaultQuery("state", "all")
	boardID, _ := strconv.ParseUint(c.Query("board_id"), 10, 64)
	pageNum, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if pageNum < 1 {
		pageNum = 1
	}
	const pageSize = 20
	threads, total := h.adminSvc.ListThreadsPage(ctx, service.AdminThreadFilter{
		Keyword:  kw,
		BoardID:  boardID,
		State:    state,
		Page:     pageNum,
		PageSize: pageSize,
	})
	totalPages := int(math.Ceil(float64(total) / float64(pageSize)))
	if totalPages < 1 {
		totalPages = 1
	}

	data := h.adminBaseData(c, "管理后台 - 主题管理", "threads")
	data["AdminQuery"] = kw
	data["ThreadState"] = state
	data["BoardFilterID"] = boardID
	data["AllBoards"] = h.adminSvc.ListAllBoards(ctx)
	data["Threads"] = threads
	data["TotalThreads"] = total
	data["Page"] = pageNum
	data["TotalPages"] = totalPages
	c.HTML(http.StatusOK, "admin/threads.html", data)
}

// Reports 渲染管理后台举报审核页面。
func (h *Handler) Reports(c *gin.Context) {
	ctx := c.Request.Context()
	statusFilter := c.DefaultQuery("status", "pending")
	pendingCnt, handledCnt, totalCnt := h.siteSvc.GetReportCounts(ctx)
	data := h.adminBaseData(c, "管理后台 - 举报审核", "reports")
	data["ReportFilter"] = statusFilter
	data["ReportList"] = h.siteSvc.ListReports(ctx, statusFilter)
	data["ReportPendingCount"] = pendingCnt
	data["ReportHandledCount"] = handledCnt
	data["ReportTotalCount"] = totalCnt
	c.HTML(http.StatusOK, "admin/reports.html", data)
}

// Recycle 渲染管理后台内容回收站页面。
func (h *Handler) Recycle(c *gin.Context) {
	ctx := c.Request.Context()
	tab := c.DefaultQuery("tab", "threads")
	if tab != "replies" {
		tab = "threads"
	}
	data := h.adminBaseData(c, "管理后台 - 回收站", "recycle")
	data["RecycleTab"] = tab
	data["DeletedThreads"] = h.adminSvc.ListDeletedThreads(ctx)
	data["DeletedReplies"] = h.adminSvc.ListDeletedReplies(ctx)
	c.HTML(http.StatusOK, "admin/recycle.html", data)
}

// Boards 渲染管理后台版块与分类管理页面。
func (h *Handler) Boards(c *gin.Context) {
	ctx := c.Request.Context()
	tab := c.DefaultQuery("tab", "boards")
	cats := h.adminSvc.ListAllBoardCategories(ctx)
	catMap := make(map[string]string, len(cats))
	for _, cat := range cats {
		catMap[cat.Code] = cat.Name
	}
	data := h.adminBaseData(c, "管理后台 - 版块与分类管理", "boards")
	data["BoardTab"] = tab
	data["Boards"] = h.adminSvc.ListAllBoards(ctx)
	data["Categories"] = cats
	data["CategoryNameMap"] = catMap
	data["BoardIcons"] = model.BoardIcons
	data["BoardTones"] = model.BoardTones
	c.HTML(http.StatusOK, "admin/boards.html", data)
}

// APIModerateThread 处理主题置顶、加精、锁定或删除等管理操作的后台接口请求。
func (h *Handler) APIModerateThread(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		Action          string `json:"action" binding:"required"`
		TargetBoardSlug string `json:"target_board_slug"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.ModerateThread(c.Request.Context(), middleware.CurrentUser(c), id, req.Action, req.TargetBoardSlug, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APIResolveReport 处理审核并处置举报记录的后台接口请求。
func (h *Handler) APIResolveReport(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		Action string `json:"action" binding:"required"`
		Note   string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.siteSvc.ResolveReport(c.Request.Context(), middleware.CurrentUser(c), id, req.Action, req.Note, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APIRecycleAction 处理回收站内主题或回复的恢复与彻底删除请求。
func (h *Handler) APIRecycleAction(c *gin.Context) {
	var req struct {
		TargetType string `json:"target_type" binding:"required"`
		ID         uint64 `json:"id" binding:"required"`
		Action     string `json:"action" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.RecycleAction(c.Request.Context(), middleware.CurrentUser(c), req.TargetType, req.ID, req.Action, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APISaveBoard 处理新增或更新版块信息的后台接口请求。
func (h *Handler) APISaveBoard(c *gin.Context) {
	var req struct {
		ID          uint64  `json:"id"`
		Slug        string  `json:"slug"`
		GroupName   string  `json:"group_name"`
		Category    string  `json:"category"`
		Name        string  `json:"name" binding:"required"`
		Description string  `json:"description"`
		Notice      string  `json:"notice"`
		Icon        string  `json:"icon"`
		Tone        string  `json:"tone"`
		SortOrder   int     `json:"sort_order"`
		IsHidden    bool    `json:"is_hidden"`
		Moderators  *string `json:"moderators"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.SaveBoard(c.Request.Context(), middleware.CurrentUser(c),
		req.ID, req.Slug, req.GroupName, req.Category, req.Name, req.Description, req.Notice, req.Icon, req.Tone, req.SortOrder, req.IsHidden, req.Moderators, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APISetBoardModerators 处理单独更新版块版主名单的后台接口请求。
func (h *Handler) APISetBoardModerators(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	var req struct {
		Moderators string `json:"moderators"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	mods, err := h.adminSvc.SetBoardModerators(c.Request.Context(), middleware.CurrentUser(c), id, req.Moderators, c.ClientIP())
	if err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"moderators": mods})
}

// APIDeleteBoard 处理删除指定版块的后台接口请求。
func (h *Handler) APIDeleteBoard(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.DeleteBoard(c.Request.Context(), middleware.CurrentUser(c), id, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APISaveBoardCategory 处理新增或更新版块分类的后台接口请求。
func (h *Handler) APISaveBoardCategory(c *gin.Context) {
	var req struct {
		ID         uint64 `json:"id"`
		Code       string `json:"code"`
		Name       string `json:"name" binding:"required"`
		ShowOnHome bool   `json:"show_on_home"`
		SortOrder  int    `json:"sort_order"`
		IsActive   bool   `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.SaveBoardCategory(c.Request.Context(), middleware.CurrentUser(c),
		req.ID, req.Code, req.Name, req.ShowOnHome, req.SortOrder, req.IsActive, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APIDeleteBoardCategory 处理删除指定版块分类的后台接口请求。
func (h *Handler) APIDeleteBoardCategory(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.adminSvc.DeleteBoardCategory(c.Request.Context(), middleware.CurrentUser(c), id, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// Templates 渲染管理后台发帖参考模板管理页。
func (h *Handler) Templates(c *gin.Context) {
	data := h.adminBaseData(c, "管理后台 - 发帖模板", "templates")
	data["TemplateList"] = h.siteSvc.ListAllPostTemplates(c.Request.Context())
	data["BoardIcons"] = model.BoardIcons
	c.HTML(http.StatusOK, "admin/templates.html", data)
}

// APISavePostTemplate 处理新增或更新发帖参考模板的后台接口请求。
func (h *Handler) APISavePostTemplate(c *gin.Context) {
	var req struct {
		ID        uint64 `json:"id"`
		Code      string `json:"code"`
		Name      string `json:"name" binding:"required"`
		Icon      string `json:"icon"`
		TitleHint string `json:"title_hint"`
		ContentMD string `json:"content_md" binding:"required"`
		SortOrder int    `json:"sort_order"`
		IsActive  bool   `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.siteSvc.SavePostTemplate(c.Request.Context(), middleware.CurrentUser(c),
		req.ID, req.Code, req.Name, req.Icon, req.TitleHint, req.ContentMD, req.SortOrder, req.IsActive, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}

// APIDeletePostTemplate 处理删除指定发帖参考模板的后台接口请求。
func (h *Handler) APIDeletePostTemplate(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		handler.JSONErr(c, service.ErrInvalidInput)
		return
	}
	if err := h.siteSvc.DeletePostTemplate(c.Request.Context(), middleware.CurrentUser(c), id, c.ClientIP()); err != nil {
		handler.JSONErr(c, err)
		return
	}
	handler.JSONOk(c, gin.H{"ok": true})
}
