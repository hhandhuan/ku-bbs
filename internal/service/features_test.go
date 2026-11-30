package service

import (
	"strings"
	"testing"

	"kubbsv2/internal/model"
)

func TestExtractMentionsAndRender(t *testing.T) {
	src := "你好 @arvin 和 @阿强修电脑，联系 test@example.com，代码块里 `@ignored` 以及\n```\n@also_ignored\n```\n再提醒一次 @arvin"
	mentions := ExtractMentions(src)
	if len(mentions) != 2 {
		t.Fatalf("expected 2 unique mentions, got %v", mentions)
	}
	if mentions[0] != "arvin" || mentions[1] != "阿强修电脑" {
		t.Fatalf("unexpected mentions order/values: %v", mentions)
	}

	md := NewMarkdownRenderer()
	html := md.RenderSafeHTML(src)
	if !strings.Contains(html, `class="forum-mention"`) || !strings.Contains(html, `href="/u/arvin"`) {
		t.Fatalf("expected linkified mention in HTML, got: %s", html)
	}
	if strings.Contains(html, `href="/u/ignored"`) || strings.Contains(html, `href="/u/also_ignored"`) {
		t.Fatalf("mentions inside code blocks should NOT be linkified, got: %s", html)
	}
	if strings.Contains(html, `href="/u/example"`) {
		t.Fatalf("emails should NOT be linkified as mentions, got: %s", html)
	}
}

func TestSensitiveFilter(t *testing.T) {
	words := "代开发票\nBadWord, 博彩"

	if _, err := applySensitiveFilter("专业代开发票服务", words, "block"); err == nil {
		t.Fatal("expected error in block mode")
	}
	if _, err := applySensitiveFilter("this is badword test", words, "block"); err == nil {
		t.Fatal("expected case-insensitive match in block mode")
	}

	masked, err := applySensitiveFilter("不要相信BADWORD和博彩信息", words, "mask")
	if err != nil {
		t.Fatalf("unexpected error in mask mode: %v", err)
	}
	if strings.Contains(strings.ToLower(masked), "badword") || strings.Contains(masked, "博彩") {
		t.Fatalf("expected sensitive words to be masked, got: %s", masked)
	}
	if !strings.Contains(masked, "*******") || !strings.Contains(masked, "**") {
		t.Fatalf("expected asterisk mask matching rune length, got: %s", masked)
	}
}

func TestUserLevels(t *testing.T) {
	cases := []struct {
		rep  uint
		want int
	}{
		{0, 1},
		{15, 2},
		{50, 3},
		{120, 4},
		{250, 5},
		{500, 6},
		{1000, 7},
		{2500, 8},
	}
	for _, tc := range cases {
		u := model.User{Reputation: tc.rep}
		if got := u.Level(); got != tc.want {
			t.Fatalf("reputation %d: want LV%d, got LV%d", tc.rep, tc.want, got)
		}
		if u.LevelLabel() == "" {
			t.Fatalf("reputation %d: empty level label", tc.rep)
		}
	}
}

func TestArithmeticCaptchaGeneration(t *testing.T) {
	for i := 0; i < 30; i++ {
		expr, ans := generateArithmeticExpr()
		if ans <= 0 {
			t.Fatalf("expected positive answer for %q, got %d", expr, ans)
		}
		svg := renderArithmeticSVG(expr)
		if !strings.HasPrefix(svg, "<svg ") || !strings.Contains(svg, expr) {
			t.Fatalf("invalid captcha SVG: %s", svg)
		}
	}
}
