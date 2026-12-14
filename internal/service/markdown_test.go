package service

import (
	"strings"
	"testing"
)

func TestMarkdownRenderer(t *testing.T) {
	r := NewMarkdownRenderer()

	src := "# 标题\r\n\r\n" +
		"**粗体** 与 [外链](https://example.com)\r\n\r\n" +
		"![配图](/static/uploads/202611/demo.png)\r\n\r\n" +
		"- [x] 已完成\r\n- [ ] 待办\r\n\r\n" +
		"| 列A | 列B |\r\n| :--- | ---: |\r\n| 1 | 2 |\r\n\r\n" +
		"```go\nfmt.Println(\"hi\")\n```\r\n\r\n" +
		"<script>alert(1)</script><img src=x onerror=alert(2)>"

	out := r.RenderSafeHTML(src)

	checks := []string{
		"<h1>标题</h1>",
		"<strong>粗体</strong>",
		`href="https://example.com"`,
		`target="_blank"`,
		`src="/static/uploads/202611/demo.png"`,
		`type="checkbox"`,
		"<table>",
		`<code class="language-go">`,
	}
	for _, want := range checks {
		if !strings.Contains(out, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, out)
		}
	}

	forbidden := []string{"<script>", "onerror=", "alert(1)", "alert(2)"}
	for _, bad := range forbidden {
		if strings.Contains(out, bad) {
			t.Errorf("expected output NOT to contain %q, got:\n%s", bad, out)
		}
	}
}

func TestMarkdownRendererDoesNotLinkifyFilePaths(t *testing.T) {
	r := NewMarkdownRenderer()

	src := "文件路径 src/server/upgrade/handler/firebase.go 不应变成链接\n\n" +
		"行内代码 `src/server/upgrade/handler/firebase.go` 不应变成链接\n\n" +
		"相对路径代码链接 [`src/server/upgrade/handler/firebase.go`](src/server/upgrade/handler/firebase.go) 应保留 code 但不可跳转\n\n" +
		"本地文件协议 [`src/server/upgrade/handler/firebase.go`](file:///Users/demo/src/server/upgrade/handler/firebase.go) 不可跳转\n\n" +
		"```text\nsrc/server/upgrade/handler/firebase.go\n```\n\n" +
		"显式链接 https://example.com/path 与 [站内](/t/1) 仍应保留"

	out := r.RenderSafeHTML(src)

	if strings.Contains(out, `href="http://firebase.go"`) ||
		strings.Contains(out, `href="src/server/upgrade/handler/firebase.go"`) ||
		strings.Contains(out, `firebase.go</code></a>`) ||
		strings.Contains(out, "firebase.go</a>") {
		t.Fatalf("file path should not be linkified or clickable, got:\n%s", out)
	}
	if !strings.Contains(out, `<code>src/server/upgrade/handler/firebase.go</code>`) {
		t.Fatalf("expected inline code to be preserved, got:\n%s", out)
	}
	if !strings.Contains(out, `href="https://example.com/path"`) || !strings.Contains(out, `href="/t/1"`) {
		t.Fatalf("explicit https and site-absolute URLs should still be preserved, got:\n%s", out)
	}
}
