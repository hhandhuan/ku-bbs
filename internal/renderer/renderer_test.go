package renderer

import (
	"html"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"kubbsv2/internal/config"
	"kubbsv2/internal/model"
	"kubbsv2/internal/service"
)

func TestPreloadAllTemplates(t *testing.T) {
	dir := filepath.Join("..", "..", "web", "templates")
	r, err := New(dir, false)
	if err != nil {
		t.Fatalf("failed to preload templates: %v", err)
	}
	expected := []string{
		"front/index.html",
		"front/boards.html",
		"front/board.html",
		"front/thread.html",
		"front/new_post.html",
		"front/profile.html",
		"front/settings.html",
		"front/notifications.html",
		"front/auth.html",
		"front/error.html",
		"admin/dashboard.html",
		"admin/users.html",
		"admin/threads.html",
		"admin/reports.html",
		"admin/recycle.html",
		"admin/boards.html",
		"admin/ads.html",
		"admin/announcements.html",
		"admin/links.html",
		"admin/settings.html",
		"admin/rbac.html",
		"admin/logs.html",
	}
	for _, name := range expected {
		if _, ok := r.cache[name]; !ok {
			t.Errorf("expected template %s to be preloaded", name)
		}
	}
}

func TestExecuteEditorAndCleanPages(t *testing.T) {
	dir := filepath.Join("..", "..", "web", "templates")
	r, err := New(dir, false)
	if err != nil {
		t.Fatalf("failed to preload templates: %v", err)
	}

	user := &model.User{ID: 1, Username: "alice", Email: "alice@example.com", RoleTitle: "注册会员", Coins: 100}
	board := model.Board{ID: 1, Slug: "tech", Name: "技术讨论", GroupName: "技术", CanViewerPost: true, AllowReply: true}
	thread := &model.Thread{ID: 42, BoardID: 1, UserID: 1, Title: "测试标题", ContentMD: "正文内容", Board: board, Author: *user}

	base := func() map[string]any {
		return map[string]any{
			"Title":        "KuBBS",
			"SiteName":     "KuBBS",
			"SiteConfig":   service.DefaultSiteConfig("KuBBS"),
			"UploadConfig": config.UploadConfig{},
			"Theme":        "light",
			"ActiveNav":    "home",
			"UnreadCount":  0,
			"Ads":          map[string]*model.AdSlot{},
			"CurrentUser":  user,
			"ProfileUser":  user,
		}
	}

	cases := []struct {
		name     string
		tmpl     string
		extra    map[string]any
		mustHave []string
	}{
		{
			name: "notification_pages", tmpl: "front/notifications.html",
			extra:    map[string]any{"ActiveTab": "system", "UnreadDMCount": 2, "Page": 2, "HasNext": true},
			mustHave: []string{"tab=system&page=1", "tab=system&page=3"},
		},
		{
			name: "message_history", tmpl: "front/notifications.html",
			extra:    map[string]any{"ActiveTab": "messages", "UnreadDMCount": 2, "ActivePeer": user, "Conversations": []service.ConversationSummary{{Peer: *user, UnreadCount: 2}}, "Page": 2, "HasNext": true, "History": 2, "HasOlder": true},
			mustHave: []string{"history=3", "history=1", "返回最新消息并回复", "下一页"},
		},
		{
			name: "new_post_create",
			tmpl: "front/new_post.html",
			extra: map[string]any{
				"Boards":      []model.Board{board},
				"PresetBoard": "tech",
				"IsEdit":      false,
			},
			mustHave: []string{`data-md-shell`, `data-mode="compact"`, `id="editorContent"`, `js-toggle-post-extra`},
		},
		{
			name: "new_post_edit",
			tmpl: "front/new_post.html",
			extra: map[string]any{
				"Boards":  []model.Board{board},
				"Thread":  thread,
				"TagsStr": "Go, 论坛",
				"IsEdit":  true,
			},
			mustHave: []string{`data-md-shell`, `id="editorContent"`, `正文内容`},
		},
		{
			name: "thread_reply_and_edit_modal",
			tmpl: "front/thread.html",
			extra: map[string]any{
				"Thread":        &model.Thread{ID: 42, BoardID: 1, UserID: 1, Title: "测试标题", ContentMD: "正文内容", Board: board, Author: *user, AcceptedReplyID: func() *uint64 { v := uint64(99); return &v }()},
				"AcceptedReply": &model.Reply{ID: 99, ThreadID: 42, UserID: 2, FloorNum: 2, ContentMD: "被采纳回复", ContentHTML: "<p>被采纳回复</p>", Author: model.User{ID: 2, Username: "bob", RoleTitle: "热心坛友"}},
				"Replies": []model.Reply{
					{ID: 99, ThreadID: 42, UserID: 2, FloorNum: 2, ContentMD: "被采纳回复", ContentHTML: "<p>被采纳回复</p>", LikesCount: 6, TipsTotal: 15, Author: model.User{ID: 2, Username: "bob", RoleTitle: "热心坛友"}},
				},
				"TotalReplies":    int64(1),
				"CanReplyInBoard": true,
				"ReplyPage":       1,
				"TotalReplyPages": 1,
				"ReplySort":       "asc",
			},
			mustHave: []string{`id="replyTextarea"`, `id="editReplyContent"`, `data-scope="reply"`, `forum-thread-hero`, `forum-author-spotlight`, `forum-reply-accepted-badge`, `forum-accepted-anchor`, `forum-reply-tip-grid`, `?sort=hot#replies`, `js-user-card-trigger`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := base()
			for k, v := range tc.extra {
				data[k] = v
			}
			rec := httptest.NewRecorder()
			if err := r.Instance(tc.tmpl, data).Render(rec); err != nil {
				t.Fatalf("render %s failed: %v", tc.tmpl, err)
			}
			body := rec.Body.String()
			for _, sub := range tc.mustHave {
				if !strings.Contains(body, sub) {
					t.Errorf("%s output missing %q", tc.name, sub)
				}
			}
		})
	}
}

func TestHomeAndBoardPaginationLinks(t *testing.T) {
	dir := filepath.Join("..", "..", "web", "templates")
	r, err := New(dir, false)
	if err != nil {
		t.Fatalf("failed to preload templates: %v", err)
	}

	user := &model.User{ID: 1, Username: "alice", Email: "alice@example.com", RoleTitle: "注册会员"}
	board := model.Board{ID: 1, Slug: "tech", Name: "技术讨论", GroupName: "技术", CanViewerPost: true, AllowReply: true}
	thread := model.Thread{ID: 42, BoardID: 1, UserID: 1, Title: "测试标题", Board: board, Author: *user}

	base := func() map[string]any {
		return map[string]any{
			"Title":        "KuBBS",
			"SiteName":     "KuBBS",
			"SiteConfig":   service.DefaultSiteConfig("KuBBS"),
			"UploadConfig": config.UploadConfig{},
			"Theme":        "light",
			"ActiveNav":    "home",
			"UnreadCount":  0,
			"Ads":          map[string]*model.AdSlot{},
			"CurrentUser":  user,
			"Stats":        service.CommunityStats{},
		}
	}

	hrefPattern := regexp.MustCompile(`<a[^>]+class="page-link[^"]*"[^>]+href="([^"]+)"[^>]*>([^<]+)</a>`)

	t.Run("home_pagination_and_tabs", func(t *testing.T) {
		data := base()
		data["Threads"] = []model.Thread{thread}
		data["TotalThreads"] = int64(50)
		data["Page"] = 2
		data["TotalPages"] = 5
		data["Filter"] = "all"
		data["SortBy"] = "replies"
		data["Query"] = "测试"
		data["ActiveTag"] = "Go语言"
		data["CheckinCount"] = int64(3)
		data["CheckinStreak"] = 2

		rec := httptest.NewRecorder()
		if err := r.Instance("front/index.html", data).Render(rec); err != nil {
			t.Fatalf("render front/index.html failed: %v", err)
		}
		body := rec.Body.String()
		if strings.Contains(body, "%3d") || strings.Contains(body, "%26") || strings.Contains(body, "%25") {
			t.Fatalf("rendered html contains broken url-encoded query delimiters or double-encoding")
		}

		gotPages := map[string]url.Values{}
		for _, m := range hrefPattern.FindAllStringSubmatch(body, -1) {
			rawHref := html.UnescapeString(m[1])
			label := strings.TrimSpace(m[2])
			u, err := url.Parse(rawHref)
			if err != nil {
				t.Fatalf("invalid pagination href %q: %v", rawHref, err)
			}
			if u.Path != "/" {
				t.Errorf("label %q path = %q, want /", label, u.Path)
			}
			gotPages[label] = u.Query()
		}

		checks := map[string]string{"上一页": "1", "1": "1", "3": "3", "下一页": "3"}
		for label, wantPage := range checks {
			q, ok := gotPages[label]
			if !ok {
				t.Fatalf("missing pagination link %q", label)
			}
			if q.Get("page") != wantPage {
				t.Errorf("link %q page = %q, want %q", label, q.Get("page"), wantPage)
			}
			if q.Get("filter") != "all" || q.Get("sort") != "replies" || q.Get("q") != "测试" || q.Get("tag") != "Go语言" {
				t.Errorf("link %q unexpected query params: %v", label, q)
			}
		}
	})

	t.Run("board_pagination_and_tabs", func(t *testing.T) {
		data := base()
		data["Board"] = &board
		data["Threads"] = []model.Thread{thread}
		data["TotalThreads"] = int64(40)
		data["Page"] = 1
		data["TotalPages"] = 3
		data["Filter"] = "digest"
		data["BoardQuery"] = "并发"

		rec := httptest.NewRecorder()
		if err := r.Instance("front/board.html", data).Render(rec); err != nil {
			t.Fatalf("render front/board.html failed: %v", err)
		}
		body := rec.Body.String()
		if strings.Contains(body, "%3d") || strings.Contains(body, "%26") || strings.Contains(body, "%25") {
			t.Fatalf("rendered html contains broken url-encoded query delimiters or double-encoding")
		}

		gotPages := map[string]url.Values{}
		for _, m := range hrefPattern.FindAllStringSubmatch(body, -1) {
			rawHref := html.UnescapeString(m[1])
			label := strings.TrimSpace(m[2])
			u, err := url.Parse(rawHref)
			if err != nil {
				t.Fatalf("invalid board pagination href %q: %v", rawHref, err)
			}
			if u.Path != "/b/tech" {
				t.Errorf("label %q path = %q, want /b/tech", label, u.Path)
			}
			gotPages[label] = u.Query()
		}

		for _, label := range []string{"2", "下一页"} {
			q, ok := gotPages[label]
			if !ok {
				t.Fatalf("missing board pagination link %q", label)
			}
			if q.Get("page") != "2" || q.Get("filter") != "digest" || q.Get("q") != "并发" {
				t.Errorf("board link %q unexpected query params: %v", label, q)
			}
		}
	})
}

func TestThreadDeletedReplyPlaceholder(t *testing.T) {
	dir := filepath.Join("..", "..", "web", "templates")
	r, err := New(dir, false)
	if err != nil {
		t.Fatalf("failed to preload templates: %v", err)
	}

	deletedAt := time.Now()
	author := model.User{ID: 2, Username: "bob", Avatar: "/static/avatars/avatar-2.svg", RoleTitle: "注册会员"}
	board := model.Board{ID: 1, Slug: "tech", Name: "技术讨论", CanViewerPost: true, AllowReply: true}
	thread := &model.Thread{ID: 42, BoardID: 1, UserID: 1, Title: "测试标题", ContentHTML: "<p>正文</p>", Board: board, Author: model.User{ID: 1, Username: "alice"}}

	data := map[string]any{
		"Title":           "测试标题",
		"SiteName":        "KuBBS",
		"SiteConfig":      service.DefaultSiteConfig("KuBBS"),
		"UploadConfig":    config.UploadConfig{},
		"Theme":           "light",
		"ActiveNav":       "home",
		"UnreadCount":     0,
		"Ads":             map[string]*model.AdSlot{},
		"CurrentUser":     &author,
		"Thread":          thread,
		"Replies":         []model.Reply{{ID: 10, ThreadID: 42, UserID: 2, FloorNum: 2, DeletedAt: &deletedAt, ContentHTML: "<p>绝不应显示</p>", Author: author}},
		"TotalReplies":    int64(1),
		"CanReplyInBoard": true,
		"ReplyPage":       1,
		"TotalReplyPages": 1,
		"ReplySort":       "asc",
	}

	rec := httptest.NewRecorder()
	if err := r.Instance("front/thread.html", data).Render(rec); err != nil {
		t.Fatalf("render front/thread.html failed: %v", err)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`class="forum-reply-floor is-deleted"`,
		`/static/avatars/avatar-2.svg`,
		`bob`,
		`#2楼`,
		`forum-reply-deleted-body`,
		`这条回复已被作者删除`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("deleted reply output missing %q", want)
		}
	}
	for _, forbid := range []string{`绝不应显示`, `js-like-reply`, `js-delete-own-reply`} {
		if strings.Contains(body, forbid) {
			t.Errorf("deleted reply output should not contain %q", forbid)
		}
	}
}

func TestThreadLightInteractionsRender(t *testing.T) {
	dir := filepath.Join("..", "..", "web", "templates")
	r, err := New(dir, false)
	if err != nil {
		t.Fatalf("failed to preload templates: %v", err)
	}

	viewer := &model.User{ID: 2, Username: "bob", RoleTitle: "注册会员"}
	board := model.Board{ID: 1, Slug: "qa", Name: "问答求助", CanViewerPost: true, AllowReply: true}
	thread := &model.Thread{
		ID: 55, BoardID: 1, UserID: 1, Title: "如何优化分页查询？", ContentHTML: "<p>请问如何优化</p>",
		Board: board, Author: model.User{ID: 1, Username: "alice"},
		MeTooCount: 4, MeTooed: true,
	}
	replies := []model.Reply{
		{
			ID: 101, ThreadID: 55, UserID: 3, FloorNum: 1, ContentHTML: "<p>建联合索引</p>",
			Author: model.User{ID: 3, Username: "carol"}, HasDialogue: true,
		},
	}

	data := map[string]any{
		"Title":           thread.Title,
		"SiteName":        "KuBBS",
		"SiteConfig":      service.DefaultSiteConfig("KuBBS"),
		"UploadConfig":    config.UploadConfig{},
		"Theme":           "light",
		"ActiveNav":       "home",
		"UnreadCount":     0,
		"Ads":             map[string]*model.AdSlot{},
		"CurrentUser":     viewer,
		"IsAuthor":        false,
		"Thread":          thread,
		"Replies":         replies,
		"TotalReplies":    int64(1),
		"CanReplyInBoard": true,
		"ReplyPage":       1,
		"TotalReplyPages": 1,
		"ReplySort":       "asc",
	}

	rec := httptest.NewRecorder()
	if err := r.Instance("front/thread.html", data).Render(rec); err != nil {
		t.Fatalf("render front/thread.html failed: %v", err)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="btnMeTooThread"`,
		`已同问`,
		`js-boost-bounty`,
		`js-open-dialogue`,
		`查看对话`,
		`id="replyDialogueModal"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("thread interactions output missing %q", want)
		}
	}
}
