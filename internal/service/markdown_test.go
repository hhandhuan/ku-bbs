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
