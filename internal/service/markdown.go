package service

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"

	"kubbsv2/internal/model"
)

var (
	reFencedCode   = regexp.MustCompile("(?s)```.*?```")
	reInlineCode   = regexp.MustCompile("`[^`]+`")
	reMentionToken = regexp.MustCompile(`(^|[\s(（\[【,，。！？!?;；:：])@([\p{Han}A-Za-z0-9_-]{2,16})`)
	reHTMLCodeOrA = regexp.MustCompile(`(?is)<(pre|code|a)\b[^>]*>.*?</(pre|code|a)>|<[^>]+>`)
	// 严格自动链接正则：仅识别显式带有 http:// 或 https:// 协议头的网址，避免把 firebase.go 等文件路径误判为域名。
	reStrictAutoURL = regexp.MustCompile(`https?://[^\s<>"'` + "`" + `()\[\]{}]+`)
	// 匹配已消毒 HTML 中的 <a> 标签，用于过滤指向本地相对文件路径的无效跳转链接。
	reAnchorTag = regexp.MustCompile(`(?is)<a\b[^>]*\bhref="([^"]*)"[^>]*>(.*?)</a>`)
)

type MarkdownRenderer struct {
	md        goldmark.Markdown
	sanitizer *bluemonday.Policy
}

// NewMarkdownRenderer 创建支持 GFM 语法与安全 HTML 过滤策略的 Markdown 渲染器。
func NewMarkdownRenderer() *MarkdownRenderer {
	md := goldmark.New(
		goldmark.WithExtensions(
			extension.Table,
			extension.Strikethrough,
			extension.TaskList,
			extension.NewLinkify(
				extension.WithLinkifyAllowedProtocols([][]byte{[]byte("http:"), []byte("https:")}),
				extension.WithLinkifyURLRegexp(reStrictAutoURL),
			),
		),
		goldmark.WithRendererOptions(html.WithHardWraps()),
	)
	policy := bluemonday.UGCPolicy()
	policy.AllowRelativeURLs(true)
	policy.AllowAttrs("class").Matching(bluemonday.SpaceSeparatedTokens).OnElements("code", "pre")
	policy.AllowAttrs("class").Matching(regexp.MustCompile(`^forum-mention$`)).OnElements("a")
	policy.AllowAttrs("align").Matching(regexp.MustCompile(`^(left|center|right)$`)).OnElements("th", "td")
	policy.AllowStyles("text-align").Matching(regexp.MustCompile(`^(left|center|right)$`)).OnElements("th", "td")
	policy.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	policy.AllowAttrs("checked", "disabled").OnElements("input")
	policy.AddTargetBlankToFullyQualifiedLinks(true)

	return &MarkdownRenderer{
		md:        md,
		sanitizer: policy,
	}
}

// ExtractMentions 从 Markdown 源码中提取最多 5 个不重复的 @ 提及用户名，自动忽略代码块与邮箱格式。
func ExtractMentions(src string) []string {
	cleaned := reFencedCode.ReplaceAllString(src, " ")
	cleaned = reInlineCode.ReplaceAllString(cleaned, " ")
	matches := reMentionToken.FindAllStringSubmatch(cleaned, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]bool, model.MaxMentionsPerPost)
	out := make([]string, 0, model.MaxMentionsPerPost)
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		uname := strings.TrimSpace(m[2])
		if uname == "" || seen[uname] {
			continue
		}
		seen[uname] = true
		out = append(out, uname)
		if len(out) >= model.MaxMentionsPerPost {
			break
		}
	}
	return out
}

// linkifyMentionsHTML 遍历已消毒 HTML 的纯文本节点并将 @ 提及转换为用户主页链接，跳过代码块与已有链接标签。
func linkifyMentionsHTML(safeHTML string) string {
	// 遍历 HTML 内容时跳过 <pre>、<code>、<a> 区块及所有标签，仅对纯文本节点中的 @提及 生成链接。
	var out strings.Builder
	last := 0
	for _, loc := range reHTMLCodeOrA.FindAllStringIndex(safeHTML, -1) {
		if loc[0] > last {
			out.WriteString(replaceMentionsInText(safeHTML[last:loc[0]]))
		}
		out.WriteString(safeHTML[loc[0]:loc[1]])
		last = loc[1]
	}
	if last < len(safeHTML) {
		out.WriteString(replaceMentionsInText(safeHTML[last:]))
	}
	return out.String()
}

// replaceMentionsInText 将纯文本片段中的 @ 提及标记替换为带链接的 HTML 片段。
func replaceMentionsInText(seg string) string {
	return reMentionToken.ReplaceAllStringFunc(seg, func(full string) string {
		m := reMentionToken.FindStringSubmatch(full)
		if len(m) < 3 {
			return full
		}
		prefix, uname := m[1], m[2]
		return prefix + `<a class="forum-mention" href="/u/` + url.PathEscape(uname) + `">@` + uname + `</a>`
	})
}

// unwrapInvalidRelativeLinksHTML 移除指向非站点/非外链的相对路径 <a> 标签（如 src/foo/bar.go），保留其内部文本或 <code> 内容。
func unwrapInvalidRelativeLinksHTML(safeHTML string) string {
	return reAnchorTag.ReplaceAllStringFunc(safeHTML, func(full string) string {
		m := reAnchorTag.FindStringSubmatch(full)
		if len(m) < 3 {
			return full
		}
		href := strings.TrimSpace(m[1])
		inner := m[2]
		if isAllowedLinkHref(href) {
			return full
		}
		return inner
	})
}

// isAllowedLinkHref 判断链接地址是否为合法的网页外链、邮箱链接、站内绝对路径或页内锚点。
func isAllowedLinkHref(href string) bool {
	lower := strings.ToLower(href)
	return strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") ||
		strings.HasPrefix(href, "/") ||
		strings.HasPrefix(href, "#")
}

// RenderSafeHTML 将 Markdown 源码渲染为安全过滤后的 HTML，并自动为 @ 提及生成链接。
func (r *MarkdownRenderer) RenderSafeHTML(src string) string {
	normalized := strings.ReplaceAll(src, "\r\n", "\n")
	var buf bytes.Buffer
	if err := r.md.Convert([]byte(normalized), &buf); err != nil {
		return r.sanitizer.Sanitize(normalized)
	}
	sanitized := unwrapInvalidRelativeLinksHTML(r.sanitizer.Sanitize(buf.String()))
	return r.sanitizer.Sanitize(linkifyMentionsHTML(sanitized))
}
