package service

import (
	"regexp"
	"strings"
)

var (
	reHiddenBlock = regexp.MustCompile(`(?is)\[hide(?:=[^\]]*)?\].*?\[/hide\]|:::hide[^\n]*\n[\s\S]*?:::`)
	reMDImage     = regexp.MustCompile(`!\[[^\]]*\]\(\s*([^\s)]+?)(?:\s+"[^"]*")?\s*\)`)
)

// extractPublicImageSummary 从公开 Markdown 正文中提取首张有效图片 URL 及图片总数（自动跳过隐藏块内容）。
// 仅在发帖/编辑帖子时写时计算并持久化至 threads.cover_thumb 与 threads.image_count，列表查询零开销。
func extractPublicImageSummary(contentMD string) (string, int) {
	if !strings.Contains(contentMD, "![") {
		return "", 0
	}
	clean := reHiddenBlock.ReplaceAllString(StripHiddenBlocks(contentMD), "")
	matches := reMDImage.FindAllStringSubmatch(clean, -1)
	if len(matches) == 0 {
		return "", 0
	}
	var first string
	count := 0
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		u := strings.TrimSpace(m[1])
		if u == "" || len(u) > 500 {
			continue
		}
		if !(strings.HasPrefix(u, "/") || strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) {
			continue
		}
		if first == "" {
			first = u
		}
		count++
	}
	return first, count
}
