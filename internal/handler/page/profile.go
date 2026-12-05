package page

import (
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/middleware"
	"kubbsv2/internal/model"
)

// Profile 渲染用户个人主页，聚焦公开身份展示、活跃热力图、荣誉成就及发表的主题/回复。
func (h *Handler) Profile(c *gin.Context) {
	ctx := c.Request.Context()
	current := middleware.CurrentUser(c)
	username := c.Param("username")
	if username == "" {
		if current == nil {
			c.Redirect(http.StatusFound, "/auth?redirect=/profile")
			return
		}
		username = current.Username
	}

	target, err := h.authSvc.GetUserByUsername(ctx, username)
	if err != nil {
		h.RenderError(c, http.StatusNotFound, "用户不存在", "未找到该论坛成员。")
		return
	}

	isSelf := current != nil && current.ID == target.ID
	tab := c.DefaultQuery("tab", "threads")
	switch tab {
	case "settings":
		if isSelf {
			c.Redirect(http.StatusFound, "/settings")
			return
		}
		tab = "threads"
	case "coins":
		if isSelf {
			c.Redirect(http.StatusFound, "/coins")
			return
		}
		tab = "threads"
	case "bookmarks":
		if isSelf {
			c.Redirect(http.StatusFound, "/bookmarks")
			return
		}
		tab = "threads"
	}
	if tab != "threads" && tab != "replies" {
		tab = "threads"
	}

	profilePageSize := h.siteSvc.GetConfig(ctx).SafePageSize()
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}

	threadsCount, repliesCount := h.forumSvc.CountUserContent(ctx, target.ID)
	var (
		userThreads []model.Thread
		userReplies []model.Reply
		tabTotal    int64
	)
	if tab == "replies" {
		userReplies, tabTotal = h.forumSvc.ListUserReplies(ctx, target.ID, page, profilePageSize)
	} else {
		userThreads, tabTotal = h.forumSvc.ListUserThreads(ctx, target.ID, page, profilePageSize)
	}
	totalPages := int(math.Ceil(float64(tabTotal) / float64(profilePageSize)))
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
		if tab == "replies" {
			userReplies, _ = h.forumSvc.ListUserReplies(ctx, target.ID, page, profilePageSize)
		} else {
			userThreads, _ = h.forumSvc.ListUserThreads(ctx, target.ID, page, profilePageSize)
		}
	}

	var viewerID uint64
	if current != nil {
		viewerID = current.ID
	}
	isFollowing, followersCount, followingCount := h.authSvc.GetFollowStatus(ctx, viewerID, target.ID)

	data := h.BaseData(c, target.Username+" 的主页", "profile")
	data["ProfileUser"] = target
	data["IsSelf"] = isSelf
	data["IsFollowing"] = isFollowing
	data["FollowersCount"] = followersCount
	data["FollowingCount"] = followingCount
	data["ThreadsCount"] = threadsCount
	data["RepliesCount"] = repliesCount
	data["ActiveTab"] = tab
	data["Page"] = page
	data["TotalPages"] = totalPages
	data["TabTotal"] = tabTotal
	data["UserThreads"] = userThreads
	data["UserReplies"] = userReplies
	if h.engagementSvc != nil {
		data["Achievements"] = h.engagementSvc.SyncAndListAchievements(ctx, target)
		data["Heatmap"] = h.engagementSvc.GetUserActivityHeatmap(ctx, target.ID)
		data["PinnedThread"] = h.engagementSvc.GetPinnedThread(ctx, target.PinnedThreadID)
		data["WeeklyTopRank"] = h.engagementSvc.GetWeeklyTopRanks(ctx)[target.ID]
	}
	if isSelf {
		siteCfg := h.siteSvc.GetConfig(ctx)
		lvInfo := target.LevelInfo()
		data["DefaultCovers"] = model.DefaultCovers
		data["CoverEffectiveCost"] = model.EffectiveUploadCost(siteCfg.CoverUploadCoins, lvInfo.CoverDiscount)
	}
	c.HTML(http.StatusOK, "front/profile.html", data)
}

// Settings 渲染当前登录用户的账号设置页面（含个人资料、头衔/等级/勋章成就管理、装扮及登录安全）。
func (h *Handler) Settings(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/auth?redirect=/settings")
		return
	}
	ctx := c.Request.Context()
	siteCfg := h.siteSvc.GetConfig(ctx)
	lvInfo := user.LevelInfo()

	data := h.BaseData(c, "账号设置", "settings")
	data["ProfileUser"] = user
	data["LevelProgress"] = user.LevelProgress()
	data["DefaultAvatars"] = model.DefaultAvatars
	data["DefaultCovers"] = model.DefaultCovers
	data["AvatarEffectiveCost"] = model.EffectiveUploadCost(siteCfg.AvatarUploadCoins, lvInfo.AvatarDiscount)
	data["CoverEffectiveCost"] = model.EffectiveUploadCost(siteCfg.CoverUploadCoins, lvInfo.CoverDiscount)

	if h.engagementSvc != nil {
		achs := h.engagementSvc.SyncAndListAchievements(ctx, user)
		unlockedCnt := 0
		for _, a := range achs {
			if a.Unlocked {
				unlockedCnt++
			}
		}
		data["Achievements"] = achs
		data["UnlockedAchievementCount"] = unlockedCnt
	}
	if h.coinSvc != nil {
		for _, item := range h.coinSvc.ListActiveShopItems(ctx) {
			if item.Code == "custom_role" {
				cp := item
				data["CustomRoleItem"] = &cp
				data["CustomRoleMinLen"] = cp.ConfigInt("min_len", 2)
				data["CustomRoleMaxLen"] = cp.ConfigInt("max_len", 8)
				break
			}
		}
	}
	c.HTML(http.StatusOK, "front/settings.html", data)
}

// Coins 渲染当前登录用户的独立铜币明细与收支账单页面。
func (h *Handler) Coins(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/auth?redirect=/coins")
		return
	}
	ctx := c.Request.Context()
	flow := c.DefaultQuery("flow", "all")
	if flow != "income" && flow != "expense" {
		flow = "all"
	}

	pageSize := h.siteSvc.GetConfig(ctx).SafePageSize()
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}

	logs, total := h.coinSvc.ListCoinLogs(ctx, user.ID, flow, page, pageSize)
	totalPages := int(math.Ceil(float64(total) / float64(pageSize)))
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
		logs, _ = h.coinSvc.ListCoinLogs(ctx, user.ID, flow, page, pageSize)
	}

	data := h.BaseData(c, "铜币明细", "coins")
	data["Summary"] = h.coinSvc.GetCoinSummary(ctx, user.ID)
	data["CoinLogs"] = logs
	data["Flow"] = flow
	data["Page"] = page
	data["TotalPages"] = totalPages
	data["TotalLogs"] = total
	c.HTML(http.StatusOK, "front/coins.html", data)
}

// Bookmarks 渲染当前登录用户的独立主题收藏夹页面。
func (h *Handler) Bookmarks(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/auth?redirect=/bookmarks")
		return
	}
	ctx := c.Request.Context()
	pageSize := h.siteSvc.GetConfig(ctx).SafePageSize()
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}

	bookmarks, total := h.forumSvc.ListUserBookmarks(ctx, user.ID, page, pageSize)
	totalPages := int(math.Ceil(float64(total) / float64(pageSize)))
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
		bookmarks, _ = h.forumSvc.ListUserBookmarks(ctx, user.ID, page, pageSize)
	}

	data := h.BaseData(c, "我的收藏", "bookmarks")
	data["Bookmarks"] = bookmarks
	data["Page"] = page
	data["TotalPages"] = totalPages
	data["TotalBookmarks"] = total
	c.HTML(http.StatusOK, "front/bookmarks.html", data)
}
