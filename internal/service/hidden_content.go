package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"kubbsv2/internal/model"
)

type hiddenBlockKind int

const (
	hiddenBlockNone hiddenBlockKind = iota
	hiddenBlockReply
	hiddenBlockCoin
)

type mdSegment struct {
	kind  hiddenBlockKind
	coins uint
	body  string
}

// HiddenViewState 描述当前访问者针对主题隐藏内容块的可见权限与统计状态。
type HiddenViewState struct {
	IsGuest     bool
	Privileged  bool // 作者本人、全局内容管理员或当前版块版主
	HasReplied  bool
	HasUnlocked bool
	UnlockCount int64
	IsPreview   bool
}

// HasHiddenBlocks 快速判断 Markdown 源码中是否可能包含自定义隐藏内容标记。
func HasHiddenBlocks(src string) bool {
	return strings.Contains(src, ":::reply") || strings.Contains(src, ":::coin")
}

// parseHiddenSegments 扫描 Markdown 源码并切分为普通段落与隐藏内容块，自动忽略代码块内的伪标记。
func parseHiddenSegments(src string) []mdSegment {
	normalized := strings.ReplaceAll(src, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	var segments []mdSegment
	var curLines []string
	curKind := hiddenBlockNone
	var curCoins uint
	inFence := false
	fenceMarker := ""

	flush := func() {
		if len(curLines) == 0 && curKind == hiddenBlockNone {
			return
		}
		segments = append(segments, mdSegment{
			kind:  curKind,
			coins: curCoins,
			body:  strings.Join(curLines, "\n"),
		})
		curLines = nil
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			marker := trimmed[:3]
			if !inFence {
				inFence = true
				fenceMarker = marker
			} else if marker == fenceMarker {
				inFence = false
				fenceMarker = ""
			}
			curLines = append(curLines, line)
			continue
		}

		if !inFence {
			if curKind == hiddenBlockNone {
				if kind, coins, ok := parseHiddenOpenLine(trimmed); ok {
					flush()
					curKind = kind
					curCoins = coins
					continue
				}
			} else if trimmed == ":::" {
				flush()
				curKind = hiddenBlockNone
				curCoins = 0
				continue
			}
		}

		curLines = append(curLines, line)
	}

	flush()
	return segments
}

func parseHiddenOpenLine(trimmed string) (hiddenBlockKind, uint, bool) {
	if trimmed == ":::reply" {
		return hiddenBlockReply, 0, true
	}
	if strings.HasPrefix(trimmed, ":::coin") {
		rest := strings.TrimSpace(strings.TrimPrefix(trimmed, ":::coin"))
		coins := uint(model.DefaultHiddenUnlockCoins)
		if strings.HasPrefix(rest, "=") {
			valStr := strings.TrimSpace(strings.TrimPrefix(rest, "="))
			if n, err := strconv.Atoi(valStr); err == nil {
				if n < model.MinHiddenUnlockCoins {
					coins = model.MinHiddenUnlockCoins
				} else if n > model.MaxHiddenUnlockCoins {
					coins = model.MaxHiddenUnlockCoins
				} else {
					coins = uint(n)
				}
			}
			return hiddenBlockCoin, coins, true
		} else if rest == "" {
			return hiddenBlockCoin, coins, true
		}
	}
	return hiddenBlockNone, 0, false
}

// StripHiddenBlocks 移除隐藏内容块的内部正文，仅保留普通公开内容（用于落库摘要与 @ 提及扫描防泄露）。
func StripHiddenBlocks(src string) string {
	if !HasHiddenBlocks(src) {
		return src
	}
	segs := parseHiddenSegments(src)
	var out []string
	for _, seg := range segs {
		if seg.kind == hiddenBlockNone && strings.TrimSpace(seg.body) != "" {
			out = append(out, seg.body)
		}
	}
	return strings.Join(out, "\n\n")
}

// ExtractThreadUnlockPrice 提取主题中声明的最高酷币解锁价格；若不含付费块则返回 0。
func ExtractThreadUnlockPrice(src string) uint {
	if !strings.Contains(src, ":::coin") {
		return 0
	}
	var maxCoins uint
	for _, seg := range parseHiddenSegments(src) {
		if seg.kind == hiddenBlockCoin && seg.coins > maxCoins {
			maxCoins = seg.coins
		}
	}
	return maxCoins
}

// RenderThreadContentForViewer 按当前访问者权限渲染包含隐藏块的主题正文 HTML。
func RenderThreadContentForViewer(md *MarkdownRenderer, threadID uint64, contentMD string, st HiddenViewState) string {
	if !HasHiddenBlocks(contentMD) {
		return md.RenderSafeHTML(contentMD)
	}
	segs := parseHiddenSegments(contentMD)
	threadPrice := ExtractThreadUnlockPrice(contentMD)

	var out strings.Builder
	for _, seg := range segs {
		switch seg.kind {
		case hiddenBlockNone:
			if strings.TrimSpace(seg.body) != "" {
				out.WriteString(md.RenderSafeHTML(seg.body))
			}
		case hiddenBlockReply:
			if st.IsPreview {
				out.WriteString(renderUnlockedHiddenCard("bi-eye", "预览：回复可见内容（发布后需坛友参与回复方可查看）", md.RenderSafeHTML(seg.body)))
			} else if st.Privileged || st.HasReplied {
				out.WriteString(renderUnlockedHiddenCard("bi-unlock-fill", "已解锁 · 回复可见内容", md.RenderSafeHTML(seg.body)))
			} else {
				actionHTML := `<a href="#replyBox" class="btn btn-sm forum-btn-primary js-jump-reply"><i class="bi bi-chat-dots me-1"></i>立即回复查看</a>`
				if st.IsGuest {
					actionHTML = fmt.Sprintf(`<a href="/auth?redirect=/t/%d" class="btn btn-sm forum-btn-primary"><i class="bi bi-box-arrow-in-right me-1"></i>登录后回复查看</a>`, threadID)
				}
				out.WriteString(renderLockedHiddenCard(
					false,
					"bi-lock-fill",
					"此处包含隐藏内容，参与回复后即可查看",
					"友善交流、认真回帖后将自动为您展开完整内容",
					actionHTML,
				))
			}
		case hiddenBlockCoin:
			price := threadPrice
			if price == 0 {
				price = seg.coins
			}
			if st.IsPreview {
				out.WriteString(renderUnlockedHiddenCard("bi-coin", fmt.Sprintf("预览：酷币付费内容（解锁定价 %d 酷币）", price), md.RenderSafeHTML(seg.body)))
			} else if st.Privileged || st.HasUnlocked {
				out.WriteString(renderUnlockedHiddenCard("bi-unlock-fill", fmt.Sprintf("已解锁 · 酷币专享内容（已有 %d 人解锁）", st.UnlockCount), md.RenderSafeHTML(seg.body)))
			} else {
				actionHTML := fmt.Sprintf(`<button type="button" class="btn btn-sm forum-btn-primary js-unlock-thread" data-thread-id="%d" data-coins="%d"><i class="bi bi-coin me-1"></i>支付 %d 酷币解锁</button>`, threadID, price, price)
				if st.IsGuest {
					actionHTML = fmt.Sprintf(`<a href="/auth?redirect=/t/%d" class="btn btn-sm forum-btn-primary"><i class="bi bi-box-arrow-in-right me-1"></i>登录后解锁（%d 酷币）</a>`, threadID, price)
				}
				out.WriteString(renderLockedHiddenCard(
					true,
					"bi-coin",
					fmt.Sprintf("本段内容需支付 %d 酷币解锁查看", price),
					fmt.Sprintf("已有 %d 位坛友解锁 · 所付酷币将全额转入作者账户", st.UnlockCount),
					actionHTML,
				))
			}
		}
	}
	return out.String()
}

func renderUnlockedHiddenCard(icon, label, innerHTML string) string {
	return fmt.Sprintf(
		`<div class="forum-hidden-block is-unlocked"><div class="forum-hidden-head"><i class="bi %s me-1"></i>%s</div><div class="forum-hidden-body">%s</div></div>`,
		icon, label, innerHTML,
	)
}

func renderLockedHiddenCard(isCoin bool, icon, title, sub, actionHTML string) string {
	extraCls := ""
	if isCoin {
		extraCls = " is-coin"
	}
	return fmt.Sprintf(
		`<div class="forum-hidden-block is-locked%s"><div class="forum-hidden-lock-main"><span class="forum-hidden-icon"><i class="bi %s"></i></span><div><div class="forum-hidden-title">%s</div><div class="forum-hidden-sub">%s</div></div></div><div class="forum-hidden-action">%s</div></div>`,
		extraCls, icon, title, sub, actionHTML,
	)
}

// ResolveThreadContentHTML 根据访问者身份、是否已回复及是否已付费动态解析主题的展示 HTML。
func (s *ForumService) ResolveThreadContentHTML(ctx context.Context, t *model.Thread, viewer *model.User, canModerate bool) {
	if t == nil || !HasHiddenBlocks(t.ContentMD) {
		return
	}
	st := HiddenViewState{
		IsGuest:    viewer == nil,
		Privileged: viewer != nil && (viewer.ID == t.UserID || viewer.IsAdmin || canModerate),
	}
	if strings.Contains(t.ContentMD, ":::coin") {
		logDBErr("hidden.count_unlocks", s.db.WithContext(ctx).Model(&model.ThreadUnlock{}).Where("thread_id = ?", t.ID).Count(&st.UnlockCount).Error, "thread_id", t.ID)
		if viewer != nil && !st.Privileged {
			var c int64
			logDBErr("hidden.check_unlocked", s.db.WithContext(ctx).Model(&model.ThreadUnlock{}).Where("user_id = ? AND thread_id = ?", viewer.ID, t.ID).Count(&c).Error, "thread_id", t.ID)
			st.HasUnlocked = c > 0
		}
	}
	if strings.Contains(t.ContentMD, ":::reply") && viewer != nil && !st.Privileged {
		var c int64
		logDBErr("hidden.check_replied", s.db.WithContext(ctx).Model(&model.Reply{}).
			Where("thread_id = ? AND user_id = ? AND deleted_at IS NULL", t.ID, viewer.ID).
			Count(&c).Error, "thread_id", t.ID)
		st.HasReplied = c > 0
	}
	t.ContentHTML = RenderThreadContentForViewer(s.md, t.ID, t.ContentMD, st)
}
