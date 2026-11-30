package renderer

import (
	"path/filepath"
	"testing"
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
		"front/notifications.html",
		"front/shop.html",
		"front/auth.html",
		"front/error.html",
		"admin/dashboard.html",
		"admin/users.html",
		"admin/threads.html",
		"admin/reports.html",
		"admin/recycle.html",
		"admin/boards.html",
		"admin/shop.html",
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
