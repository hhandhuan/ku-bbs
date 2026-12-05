package service

import (
	"strings"
	"testing"
	"time"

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

func TestStartOfLocalDayTimezone(t *testing.T) {
	shanghai := time.FixedZone("CST", 8*3600)
	earlyMorning := time.Date(2026, 12, 5, 2, 30, 45, 0, shanghai)
	got := startOfLocalDay(earlyMorning)
	want := time.Date(2026, 12, 5, 0, 0, 0, 0, shanghai)
	if !got.Equal(want) || got.Location() != shanghai {
		t.Fatalf("startOfLocalDay(%v) = %v, want %v", earlyMorning, got, want)
	}
}

func TestValidateThreadInputAndSanitizeTags(t *testing.T) {
	if _, _, err := validateThreadInput("太短", "有效正文内容测试"); err == nil {
		t.Fatal("expected short title to fail validation")
	}
	if _, _, err := validateThreadInput("合法标题测试", "太短"); err == nil {
		t.Fatal("expected short content to fail validation")
	}
	title, content, err := validateThreadInput("  合法标题测试  ", "  这是一段合法的社区讨论正文  ")
	if err != nil || title != "合法标题测试" || content != "这是一段合法的社区讨论正文" {
		t.Fatalf("unexpected validation result: title=%q content=%q err=%v", title, content, err)
	}

	tags := sanitizeThreadTags([]string{" Go ", "Redis", "Go", "", "超长标签名称一二三四五六七八九十甲乙丙丁", "MySQL", "多余第五个"})
	if len(tags) != 4 {
		t.Fatalf("expected max 4 unique tags, got %v", tags)
	}
	if tags[0] != "Go" || tags[1] != "Redis" || len([]rune(tags[2])) != 16 || tags[3] != "MySQL" {
		t.Fatalf("unexpected sanitized tags: %v", tags)
	}
}

func TestEscapeLikeKeyword(t *testing.T) {
	got := escapeLikeKeyword(`100%_test\path`)
	want := `100\%\_test\\path`
	if got != want {
		t.Fatalf("escapeLikeKeyword got %q, want %q", got, want)
	}
}

func TestUserStatusHelpers(t *testing.T) {
	normal := model.User{Status: model.UserStatusNormal}
	muted := model.User{Status: model.UserStatusMuted}
	banned := model.User{Status: model.UserStatusBanned}

	if normal.IsMuted() || normal.IsBanned() {
		t.Fatal("normal user should neither be muted nor banned")
	}
	if !muted.IsMuted() || muted.IsBanned() {
		t.Fatal("muted user status helper mismatch")
	}
	if !banned.IsBanned() || banned.IsMuted() {
		t.Fatal("banned user status helper mismatch")
	}
}

func TestDefaultSiteConfigFollowsBrandAndTiers(t *testing.T) {
	cfg := DefaultSiteConfig("极客茶馆")
	if cfg.DefaultUserSignature != "Sent from 极客茶馆" {
		t.Fatalf("expected signature to follow brand name, got %q", cfg.DefaultUserSignature)
	}
	if cfg.RegisterCoins != 80 || cfg.RegisterReputation != 5 || cfg.DailyRepCap != DefaultDailyRepCap {
		t.Fatalf("unexpected default onboarding/rep config: %+v", cfg)
	}
	if !model.IsValidBountyTier(50) || model.IsValidBountyTier(35) {
		t.Fatal("bounty tier validation mismatch")
	}
	if !model.IsValidThreadTipTier(10) || model.IsValidThreadTipTier(7) {
		t.Fatal("thread tip tier validation mismatch")
	}
}

func TestHiddenContentParsingAndRedaction(t *testing.T) {
	md := NewMarkdownRenderer()
	raw := strings.Join([]string{
		"公开导语段落",
		"",
		"```markdown",
		":::reply",
		"代码块内示例不应被识别为隐藏块",
		":::",
		"```",
		"",
		":::reply",
		"回复可见秘钥：REPLY_SECRET_7788 @alice",
		":::",
		"",
		":::coin=25",
		"付费提取码：COIN_SECRET_9900",
		":::",
	}, "\n")

	if !HasHiddenBlocks(raw) {
		t.Fatal("expected HasHiddenBlocks to be true")
	}
	if price := ExtractThreadUnlockPrice(raw); price != 25 {
		t.Fatalf("expected unlock price 25, got %d", price)
	}

	stripped := StripHiddenBlocks(raw)
	if strings.Contains(stripped, "REPLY_SECRET_7788") || strings.Contains(stripped, "COIN_SECRET_9900") {
		t.Fatalf("StripHiddenBlocks leaked hidden content: %s", stripped)
	}
	if !strings.Contains(stripped, "代码块内示例不应被识别为隐藏块") {
		t.Fatalf("StripHiddenBlocks should keep fenced code example: %s", stripped)
	}
	if mentions := ExtractMentions(stripped); len(mentions) != 0 {
		t.Fatalf("mentions inside hidden block must not leak after StripHiddenBlocks, got %v", mentions)
	}

	// Guest / locked view: neither secret may appear
	lockedHTML := RenderThreadContentForViewer(md, 42, raw, HiddenViewState{IsGuest: true, UnlockCount: 3})
	if strings.Contains(lockedHTML, "REPLY_SECRET_7788") || strings.Contains(lockedHTML, "COIN_SECRET_9900") {
		t.Fatalf("locked view leaked secret content: %s", lockedHTML)
	}
	if !strings.Contains(lockedHTML, "is-locked") || !strings.Contains(lockedHTML, "25 铜币") {
		t.Fatalf("locked view missing prompt UI: %s", lockedHTML)
	}

	// Replied only: reply secret unlocked, coin secret still locked
	repliedHTML := RenderThreadContentForViewer(md, 42, raw, HiddenViewState{HasReplied: true})
	if !strings.Contains(repliedHTML, "REPLY_SECRET_7788") || strings.Contains(repliedHTML, "COIN_SECRET_9900") {
		t.Fatalf("replied-only state mismatch: %s", repliedHTML)
	}

	// Coin unlocked only: coin secret unlocked, reply secret still locked
	paidHTML := RenderThreadContentForViewer(md, 42, raw, HiddenViewState{HasUnlocked: true, UnlockCount: 5})
	if strings.Contains(paidHTML, "REPLY_SECRET_7788") || !strings.Contains(paidHTML, "COIN_SECRET_9900") {
		t.Fatalf("paid-only state mismatch: %s", paidHTML)
	}

	// Privileged (author / moderator): both unlocked
	privHTML := RenderThreadContentForViewer(md, 42, raw, HiddenViewState{Privileged: true})
	if !strings.Contains(privHTML, "REPLY_SECRET_7788") || !strings.Contains(privHTML, "COIN_SECRET_9900") {
		t.Fatalf("privileged state should unlock all blocks: %s", privHTML)
	}

	// Price clamping check (:::coin=9999 -> MaxHiddenUnlockCoins)
	if p := ExtractThreadUnlockPrice(":::coin=9999\nx\n:::"); p != model.MaxHiddenUnlockCoins {
		t.Fatalf("expected price clamped to %d, got %d", model.MaxHiddenUnlockCoins, p)
	}
}

func TestParseModeratorUsernamesAndBoardHelper(t *testing.T) {
	got := parseModeratorUsernames(" @alice, bob，Alice ; charlie \n @bob ")
	want := []string{"alice", "bob", "charlie"}
	if len(got) != len(want) {
		t.Fatalf("parseModeratorUsernames got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("index %d: got %q, want %q", i, got[i], want[i])
		}
	}

	b := model.Board{
		Moderators: []model.User{{Username: "alice"}, {Username: "bob"}},
	}
	if s := b.ModeratorUsernames(); s != "alice, bob" {
		t.Fatalf("ModeratorUsernames() = %q, want %q", s, "alice, bob")
	}
}
