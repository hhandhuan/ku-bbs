package renderer

import (
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin/render"

	"kubbsv2/internal/model"
)

var (
	avatarTones       = []string{"av-blue", "av-teal", "av-amber", "av-slate", "av-rose", "av-green"}
	reHiddenBlock     = regexp.MustCompile(`(?s):::(?:coin=\d+|reply|login)[^\n]*\n.*?:::`)
	reFencedCodeBlock = regexp.MustCompile("(?s)```[^\\n]*\\n.*?```")
	reMarkdownImage   = regexp.MustCompile(`!\[[^\]]*\]\([^)]+\)`)
	reMarkdownLink    = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	reMarkdownSyntax  = regexp.MustCompile(`(?m)^[\s>#*\-+]+|[` + "`" + `*_~]+`)
	reMultiSpaces     = regexp.MustCompile(`\s+`)
)

type TemplateRenderer struct {
	baseDir string
	debug   bool
	cache   map[string]*template.Template
	funcs   template.FuncMap
}

// New 创建模板渲染器实例，注册模板函数并在非调试模式下预加载全部页面模板。
func New(baseDir string, debug bool) (*TemplateRenderer, error) {
	r := &TemplateRenderer{
		baseDir: baseDir,
		debug:   debug,
		cache:   make(map[string]*template.Template),
		funcs: template.FuncMap{
			"safeHTML": func(s string) template.HTML { return template.HTML(s) },
			"add":      func(a, b int) int { return a + b },
			"sub":      func(a, b int) int { return a - b },
			"dict": func(values ...any) map[string]any {
				m := make(map[string]any, len(values)/2)
				for i := 0; i+1 < len(values); i += 2 {
					if k, ok := values[i].(string); ok {
						m[k] = values[i+1]
					}
				}
				return m
			},
			"seq": func(n int) []int {
				res := make([]int, n)
				for i := range res {
					res[i] = i + 1
				}
				return res
			},
			// pageNumbers 生成紧凑的分页页码列表（0 表示省略号 "…"）。
			"pageNumbers": func(current, total int) []int {
				if total <= 0 {
					return nil
				}
				if total <= 7 {
					res := make([]int, total)
					for i := range res {
						res[i] = i + 1
					}
					return res
				}
				if current < 1 {
					current = 1
				} else if current > total {
					current = total
				}
				start := current - 2
				end := current + 2
				if current <= 4 {
					start = 2
					end = 5
				} else if current >= total-3 {
					start = total - 4
					end = total - 1
				}
				if start < 2 {
					start = 2
				}
				if end > total-1 {
					end = total - 1
				}
				res := make([]int, 0, 9)
				res = append(res, 1)
				if start > 2 {
					res = append(res, 0)
				}
				for p := start; p <= end; p++ {
					res = append(res, p)
				}
				if end < total-1 {
					res = append(res, 0)
				}
				res = append(res, total)
				return res
			},
			"initial": func(s string) string {
				runes := []rune(strings.TrimSpace(s))
				if len(runes) == 0 {
					return "K"
				}
				return string(runes[0])
			},
			"truncate": func(s string, maxLen int) string {
				runes := []rune(strings.TrimSpace(strings.ReplaceAll(s, "\n", " ")))
				if len(runes) <= maxLen {
					return string(runes)
				}
				return string(runes[:maxLen]) + "..."
			},
			"plainSummary": func(s string, maxLen int) string {
				cleaned := reHiddenBlock.ReplaceAllString(s, " [隐藏内容] ")
				cleaned = reFencedCodeBlock.ReplaceAllString(cleaned, " [代码] ")
				cleaned = reMarkdownImage.ReplaceAllString(cleaned, " [图片] ")
				cleaned = reMarkdownLink.ReplaceAllString(cleaned, "$1")
				cleaned = reMarkdownSyntax.ReplaceAllString(cleaned, " ")
				cleaned = strings.TrimSpace(reMultiSpaces.ReplaceAllString(cleaned, " "))
				runes := []rune(cleaned)
				if len(runes) <= maxLen {
					return string(runes)
				}
				return string(runes[:maxLen]) + "..."
			},
			"urlEncode": url.QueryEscape,
			// buildURL 使用 net/url 构造带查询参数的路径，避免在 html/template 中拼接 "&"/"=" 被上下文转义破坏。
			"buildURL": func(base string, kv ...any) string {
				params := url.Values{}
				for i := 0; i+1 < len(kv); i += 2 {
					k, ok := kv[i].(string)
					if !ok || k == "" || kv[i+1] == nil {
						continue
					}
					v := fmt.Sprint(kv[i+1])
					if v == "" {
						continue
					}
					params.Set(k, v)
				}
				if encoded := params.Encode(); encoded != "" {
					if strings.Contains(base, "?") {
						return base + "&" + encoded
					}
					return base + "?" + encoded
				}
				return base
			},
			"streakCycle": func(streak int) int {
				if streak <= 0 {
					return 0
				}
				return ((streak - 1) % 7) + 1
			},
			"avatarTone": func(name string) string {
				hash := 0
				for _, ch := range name {
					hash = (hash*31 + int(ch)) % len(avatarTones)
				}
				if hash < 0 {
					hash = -hash
				}
				return avatarTones[hash]
			},
			"formatTime": func(v any) string {
				var t time.Time
				switch x := v.(type) {
				case time.Time:
					t = x
				case *time.Time:
					if x != nil {
						t = *x
					}
				}
				if t.IsZero() {
					return ""
				}
				diff := time.Since(t)
				switch {
				case diff < time.Minute:
					return "刚刚"
				case diff < time.Hour:
					return fmt.Sprintf("%d 分钟前", int(diff.Minutes()))
				case diff < 24*time.Hour:
					return fmt.Sprintf("%d 小时前", int(diff.Hours()))
				case diff < 48*time.Hour:
					return "昨天 " + t.Format("15:04")
				default:
					return t.Format("2006-01-02 15:04")
				}
			},
			"formatDate": func(v any) string {
				var t time.Time
				switch x := v.(type) {
				case time.Time:
					t = x
				case *time.Time:
					if x != nil {
						t = *x
					}
				}
				if t.IsZero() {
					return ""
				}
				return t.Format("2006-01-02")
			},
			"hasUint": func(list []uint64, target uint64) bool {
				for _, v := range list {
					if v == target {
						return true
					}
				}
				return false
			},
			"roleHasPerm": func(perms []model.Permission, permID uint64) bool {
				for _, p := range perms {
					if p.ID == permID {
						return true
					}
				}
				return false
			},
		},
	}

	if !debug {
		if err := r.preload(); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// preload 扫描并预解析前台与后台所有 HTML 页面模板并写入缓存。
func (r *TemplateRenderer) preload() error {
	frontPages, err := filepath.Glob(filepath.Join(r.baseDir, "front", "*.html"))
	if err != nil {
		return err
	}
	for _, p := range frontPages {
		key := "front/" + filepath.Base(p)
		tmpl, err := r.parsePage(key)
		if err != nil {
			return fmt.Errorf("parse template %s: %w", key, err)
		}
		r.cache[key] = tmpl
	}

	adminPages, err := filepath.Glob(filepath.Join(r.baseDir, "admin", "*.html"))
	if err != nil {
		return err
	}
	for _, p := range adminPages {
		base := filepath.Base(p)
		if base == "layout.html" {
			continue
		}
		key := "admin/" + base
		tmpl, err := r.parsePage(key)
		if err != nil {
			return fmt.Errorf("parse template %s: %w", key, err)
		}
		r.cache[key] = tmpl
	}
	return nil
}

// parsePage 按布局、局部片段和页面文件组合解析指定名称的 HTML 模板。
func (r *TemplateRenderer) parsePage(name string) (*template.Template, error) {
	files := []string{filepath.Join(r.baseDir, "layouts", "base.html")}
	partials, err := filepath.Glob(filepath.Join(r.baseDir, "partials", "*.html"))
	if err != nil {
		return nil, err
	}
	files = append(files, partials...)

	if strings.HasPrefix(name, "admin/") {
		files = append(files,
			filepath.Join(r.baseDir, "admin", "layout.html"),
			filepath.Join(r.baseDir, "admin", strings.TrimPrefix(name, "admin/")),
		)
	} else {
		pageFile := strings.TrimPrefix(name, "front/")
		files = append(files, filepath.Join(r.baseDir, "front", pageFile))
	}
	return template.New("base.html").Funcs(r.funcs).ParseFiles(files...)
}

// Instance 根据模板名称和数据返回对应的 Gin HTML 渲染实例。
func (r *TemplateRenderer) Instance(name string, data any) render.Render {
	var tmpl *template.Template
	if !r.debug {
		tmpl = r.cache[name]
	}
	if tmpl == nil {
		var err error
		tmpl, err = r.parsePage(name)
		if err != nil {
			return render.String{Format: "template error: %s", Data: []any{err.Error()}}
		}
	}
	return &htmlRender{tmpl: tmpl, data: data}
}

type htmlRender struct {
	tmpl *template.Template
	data any
}

// Render 将基础模板与数据渲染并写入 HTTP 响应体。
func (h *htmlRender) Render(w http.ResponseWriter) error {
	h.WriteContentType(w)
	return h.tmpl.ExecuteTemplate(w, "base.html", h.data)
}

// WriteContentType 设置响应头的 Content-Type 为 UTF-8 编码的 HTML。
func (h *htmlRender) WriteContentType(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
}
