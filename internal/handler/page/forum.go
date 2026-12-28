package page

import (
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/middleware"
	"kubbsv2/internal/model"
	"kubbsv2/internal/service"
)

// Home 渲染社区首页，展示主题列表、分类筛选、签到状态及社区统计信息。
func (h *Handler) Home(c *gin.Context) {
	ctx := c.Request.Context()
	user := middleware.CurrentUser(c)
	var uid uint64
	if user != nil {
		uid = user.ID
	}

	filter := c.DefaultQuery("filter", "all")
	sortBy := c.DefaultQuery("sort", "default")
	keyword := strings.TrimSpace(c.Query("q"))
	activeTag := strings.TrimSpace(c.Query("tag"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}

	req := service.ThreadListFilter{
		Keyword:  keyword,
		Tag:      activeTag,
		SortBy:   sortBy,
		Page:     page,
		PageSize: h.siteSvc.GetConfig(ctx).SafePageSize(),
	}
	switch filter {
	case "all", "":
		filter = "all"
	case "digest":
		req.Digest = true
	case "hot":
		req.Hot = true
	case "following":
		if uid > 0 {
			req.FollowingUserID = uid
		} else {
			filter = "all"
		}
	default:
		req.Category = filter
	}

	homeCategories := h.forumSvc.ListHomeCategories(ctx)
	activeCats := h.forumSvc.ListActiveCategories(ctx)
	boards, err := h.forumSvc.ListBoards(ctx, uid)
	if err != nil {
		slog.Warn("home list boards failed", "error", err)
	}

	threads, total, err := h.forumSvc.ListThreads(ctx, req)
	if err != nil {
		slog.Warn("home list threads failed", "error", err)
	}
	totalPages := int(math.Ceil(float64(total) / float64(req.PageSize)))
	if totalPages < 1 {
		totalPages = 1
	}

	checkedIn, checkinCount, checkinStreak := h.coinSvc.CheckinStatus(ctx, uid)
	activeUsers, err := h.authSvc.GetActiveUsers(ctx, model.HomeActiveUsersLimit)
	if err != nil {
		slog.Warn("home get active users failed", "error", err)
	}

	activeNav := "home"
	if filter == "digest" {
		activeNav = "digest"
	}
	data := h.BaseData(c, "社区首页", activeNav)
	data["HomeCategories"] = homeCategories
	data["BoardGroups"] = groupBoardsByCategory(boards, activeCats)
	data["TotalBoards"] = len(boards)
	data["Threads"] = threads
	data["TotalThreads"] = total
	data["Page"] = page
	data["TotalPages"] = totalPages
	data["Filter"] = filter
	data["SortBy"] = sortBy
	data["ActiveTag"] = activeTag
	data["Stats"] = h.forumSvc.GetCommunityStats(ctx)
	data["HotThreads"] = h.forumSvc.GetHotThreads(ctx, model.HomeHotThreadsLimit)
	data["ActiveUsers"] = activeUsers
	data["CheckedIn"] = checkedIn
	data["CheckinCount"] = checkinCount
	data["CheckinStreak"] = checkinStreak
	data["Tags"] = h.forumSvc.GetHotTags(ctx, model.HomeHotTagsLimit)

	c.HTML(http.StatusOK, "front/index.html", data)
}

// boardGroup 表示按分类聚合后的版块分组。
type boardGroup struct {
	Name   string
	Boards []model.Board
}

// groupBoardsByCategory 按启用分类顺序对版块进行分组，未命中分类的版块回退到 GroupName 或默认分区。
func groupBoardsByCategory(boards []model.Board, activeCats []model.BoardCategory) []boardGroup {
	catNameByCode := make(map[string]string, len(activeCats))
	groupOrder := make([]string, 0, len(activeCats))
	groupMap := make(map[string][]model.Board)
	for _, cItem := range activeCats {
		catNameByCode[cItem.Code] = cItem.Name
		groupOrder = append(groupOrder, cItem.Name)
	}
	for _, b := range boards {
		gName := catNameByCode[b.Category]
		if gName == "" {
			gName = b.GroupName
		}
		if gName == "" {
			gName = "默认分区"
		}
		if _, exists := groupMap[gName]; !exists {
			found := false
			for _, o := range groupOrder {
				if o == gName {
					found = true
					break
				}
			}
			if !found {
				groupOrder = append(groupOrder, gName)
			}
		}
		groupMap[gName] = append(groupMap[gName], b)
	}
	groups := make([]boardGroup, 0, len(groupOrder))
	for _, name := range groupOrder {
		if len(groupMap[name]) > 0 {
			groups = append(groups, boardGroup{Name: name, Boards: groupMap[name]})
		}
	}
	return groups
}

// Boards 渲染全部版块列表页，并按分类对版块进行分组展示。
func (h *Handler) Boards(c *gin.Context) {
	ctx := c.Request.Context()
	var uid uint64
	viewer := middleware.CurrentUser(c)
	if viewer != nil {
		uid = viewer.ID
	}
	boards, _ := h.forumSvc.ListBoards(ctx, uid)
	h.forumSvc.AttachBoardAccess(ctx, boards, viewer)
	activeCats := h.forumSvc.ListActiveCategories(ctx)

	data := h.BaseData(c, "全部版块", "boards")
	data["BoardGroups"] = groupBoardsByCategory(boards, activeCats)
	c.HTML(http.StatusOK, "front/boards.html", data)
}

// Board 渲染单个版块详情页及其下的主题列表。
func (h *Handler) Board(c *gin.Context) {
	ctx := c.Request.Context()
	var uid uint64
	viewer := middleware.CurrentUser(c)
	if viewer != nil {
		uid = viewer.ID
	}

	slug := c.Param("slug")
	board, err := h.forumSvc.GetBoardBySlug(ctx, slug, uid)
	if err != nil {
		h.RenderError(c, http.StatusNotFound, "版块不存在", "你访问的版块可能已被隐藏或移除。")
		return
	}
	h.forumSvc.PopulateBoardAccess(ctx, board, viewer)

	filter := c.DefaultQuery("filter", "all")
	keyword := strings.TrimSpace(c.Query("q"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}

	boardPageSize := h.siteSvc.GetConfig(ctx).SafePageSize()
	threads, total, _ := h.forumSvc.ListThreads(ctx, service.ThreadListFilter{
		BoardID:  board.ID,
		Digest:   filter == "digest",
		Hot:      filter == "hot",
		Keyword:  keyword,
		Page:     page,
		PageSize: boardPageSize,
	})
	totalPages := int(math.Ceil(float64(total) / float64(boardPageSize)))
	if totalPages < 1 {
		totalPages = 1
	}
	allBoards, _ := h.forumSvc.ListBoards(ctx, uid)

	data := h.BaseData(c, board.Name, "boards")
	data["Board"] = board
	data["Threads"] = threads
	data["TotalThreads"] = total
	data["Page"] = page
	data["TotalPages"] = totalPages
	data["Filter"] = filter
	data["BoardQuery"] = keyword
	data["OtherBoards"] = allBoards
	c.HTML(http.StatusOK, "front/board.html", data)
}

// Thread 渲染主题详情页，包含投票、采纳回复、分页回复列表及相关主题。
func (h *Handler) Thread(c *gin.Context) {
	ctx := c.Request.Context()
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		h.RenderError(c, http.StatusNotFound, "主题不存在", "无效的主题编号。")
		return
	}

	viewerUser := middleware.CurrentUser(c)
	var viewerID uint64
	if viewerUser != nil {
		viewerID = viewerUser.ID
	}

	sort := c.DefaultQuery("sort", "asc")
	replyPageSize := h.siteSvc.GetConfig(ctx).SafePageSize()
	pageParam := strings.TrimSpace(c.Query("page"))
	floorParam, _ := strconv.Atoi(c.Query("floor"))
	replyPage, _ := strconv.Atoi(pageParam)
	if pageParam == "" && floorParam > 0 {
		if sort == "author" || sort == "hot" {
			sort = "asc"
		}
		replyPage = h.forumSvc.FindReplyPage(ctx, id, uint(floorParam), sort, replyPageSize)
	} else if pageParam == "last" {
		replyPage = 1 << 20 // 页码上限由 GetThreadDetail 按 totalReplyPages 自动裁剪
	}
	if replyPage < 1 {
		replyPage = 1
	}
	thread, replies, totalReplies, totalReplyPages, liked, bookmarked, err := h.forumSvc.GetThreadDetail(ctx, id, viewerID, sort, replyPage, replyPageSize)
	if err != nil {
		h.RenderError(c, http.StatusNotFound, "主题不存在", "该主题可能已被删除或不存在。")
		return
	}
	if replyPage > totalReplyPages {
		replyPage = totalReplyPages
	}

	h.forumSvc.RecordView(ctx, id, c.ClientIP())
	related, _, _ := h.forumSvc.ListThreads(ctx, service.ThreadListFilter{
		BoardID:  thread.BoardID,
		Page:     1,
		PageSize: model.RelatedThreadsLimit,
	})
	isFollowingAuthor, authorFollowers, _ := h.authSvc.GetFollowStatus(ctx, viewerID, thread.UserID)
	authorThreadsCount, _ := h.forumSvc.CountUserContent(ctx, thread.UserID)

	canModerate := h.forumSvc.CanModerateBoard(ctx, h.rbacSvc, viewerUser, thread.BoardID)
	h.forumSvc.ResolveThreadContentHTML(ctx, thread, viewerUser, canModerate)
	h.forumSvc.AttachThreadPageInteractions(ctx, thread, replies, viewerID)
	canReplyInBoard, boardReplyBlockReason := thread.Board.EvaluateReplyAccess(viewerUser, canModerate)

	data := h.BaseData(c, thread.Title, "home")
	data["CanModerate"] = canModerate
	data["CanReplyInBoard"] = canReplyInBoard
	data["BoardReplyBlockReason"] = boardReplyBlockReason
	if canModerate {
		allBoards, _ := h.forumSvc.ListBoards(ctx, viewerID)
		data["AllBoards"] = allBoards
	}
	data["Thread"] = thread
	data["BoardModIDs"] = h.forumSvc.GetBoardModeratorIDs(ctx, thread.BoardID)
	data["AcceptedReply"] = h.forumSvc.GetAcceptedReply(ctx, thread.AcceptedReplyID)
	data["Poll"] = h.forumSvc.GetThreadPoll(ctx, thread.ID, viewerID)
	data["Replies"] = replies
	data["TotalReplies"] = totalReplies
	data["ReplyPage"] = replyPage
	data["TotalReplyPages"] = totalReplyPages
	data["Liked"] = liked
	data["Bookmarked"] = bookmarked
	data["ReplySort"] = sort
	data["RelatedThreads"] = related
	data["IsAuthor"] = viewerID > 0 && viewerID == thread.UserID
	data["IsFollowingAuthor"] = isFollowingAuthor
	data["AuthorFollowersCount"] = authorFollowers
	data["AuthorThreadsCount"] = authorThreadsCount
	c.HTML(http.StatusOK, "front/thread.html", data)
}

// NewPost 渲染发表新主题页面，未登录用户将重定向至登录页。
func (h *Handler) NewPost(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/auth?redirect="+url.QueryEscape(c.Request.URL.RequestURI()))
		return
	}
	if user.IsMuted() || user.IsBanned() {
		h.RenderError(c, http.StatusForbidden, "暂不可发言", "当前账号处于禁言状态，暂不可发表新主题。")
		return
	}

	ctx := c.Request.Context()
	boards, _ := h.forumSvc.ListBoards(ctx, user.ID)
	h.forumSvc.AttachBoardAccess(ctx, boards, user)

	presetBoard := strings.TrimSpace(c.Query("board"))
	var firstPostableSlug string
	var blockedNotice string
	for _, b := range boards {
		if b.CanViewerPost && firstPostableSlug == "" {
			firstPostableSlug = b.Slug
		}
	}
	if presetBoard != "" {
		for _, b := range boards {
			if b.Slug == presetBoard && !b.CanViewerPost {
				blockedNotice = fmt.Sprintf("「%s」当前不可发布新主题（%s），已自动为您切换至可发帖版块。", b.Name, b.PostBlockReason)
				presetBoard = firstPostableSlug
				break
			}
		}
	} else {
		presetBoard = firstPostableSlug
	}

	data := h.BaseData(c, "发表新主题", "home")
	data["Boards"] = boards
	data["PostTemplates"] = h.siteSvc.ListActivePostTemplates(ctx)
	data["PresetBoard"] = presetBoard
	data["BlockedPresetNotice"] = blockedNotice
	data["NoPostableBoard"] = firstPostableSlug == ""
	data["IsEdit"] = false
	c.HTML(http.StatusOK, "front/new_post.html", data)
}

// EditPost 渲染编辑主题页面，仅允许主题作者本人访问。
func (h *Handler) EditPost(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/auth?redirect="+url.QueryEscape(c.Request.URL.RequestURI()))
		return
	}
	if user.IsMuted() || user.IsBanned() {
		h.RenderError(c, http.StatusForbidden, "暂不可发言", "当前账号处于禁言状态，暂不可编辑主题。")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		h.RenderError(c, http.StatusNotFound, "主题不存在", "无效的主题编号。")
		return
	}
	ctx := c.Request.Context()
	thread, _, _, _, _, _, err := h.forumSvc.GetThreadDetail(ctx, id, user.ID, "asc", 1, 1)
	if err != nil {
		h.RenderError(c, http.StatusNotFound, "主题不存在", "未找到要编辑的主题。")
		return
	}
	if thread.UserID != user.ID {
		h.RenderError(c, http.StatusForbidden, "无权编辑", "仅主题作者本人可编辑此内容。")
		return
	}

	boards, _ := h.forumSvc.ListBoards(ctx, user.ID)
	h.forumSvc.AttachBoardAccess(ctx, boards, user)
	for i := range boards {
		if boards[i].ID == thread.BoardID {
			boards[i].CanViewerPost = true
			boards[i].PostBlockReason = ""
		}
	}

	data := h.BaseData(c, "编辑主题", "home")
	data["Boards"] = boards
	data["Thread"] = thread
	data["BoardModIDs"] = h.forumSvc.GetBoardModeratorIDs(ctx, thread.BoardID)
	data["TagsStr"] = strings.Join(thread.ParseTags(), ", ")
	data["IsEdit"] = true
	c.HTML(http.StatusOK, "front/new_post.html", data)
}
