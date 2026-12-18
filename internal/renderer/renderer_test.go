package renderer

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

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
