package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"kubbsv2/internal/model"
	"kubbsv2/internal/service"
)

var (
	onlinePingCache     sync.Map
	onlinePingLastSweep atomic.Int64
	rateLimitScript     = redis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if current == 1 or redis.call("TTL", KEYS[1]) < 0 then
    redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
return current
`)
)

// touchOnlineMember 按 60 秒节流窗口更新当前用户或访客 IP 的在线活跃时间戳，避免每次请求写放大。
func touchOnlineMember(c *gin.Context, rdb *redis.Client, member string) {
	if rdb == nil || member == "" {
		return
	}
	now := time.Now().Unix()
	if prev, ok := onlinePingCache.Load(member); ok {
		if last, ok2 := prev.(int64); ok2 && now-last < 60 {
			return
		}
	}
	onlinePingCache.Store(member, now)
	sweepExpiredOnlinePings(now)
	if err := rdb.ZAdd(c.Request.Context(), "kubbs:online:users", redis.Z{
		Score:  float64(now),
		Member: member,
	}).Err(); err != nil {
		slog.Warn("online_ping_failed", "member", member, "error", err)
	}
}

// sweepExpiredOnlinePings 定期清理超过 60 秒节流窗口的在线缓存条目，避免长期运行导致内存无限增长。
func sweepExpiredOnlinePings(now int64) {
	const sweepInterval = 300
	last := onlinePingLastSweep.Load()
	if now-last < sweepInterval {
		return
	}
	if !onlinePingLastSweep.CompareAndSwap(last, now) {
		return
	}
	onlinePingCache.Range(func(k, v any) bool {
		if ts, ok := v.(int64); !ok || now-ts >= 60 {
			onlinePingCache.Delete(k)
		}
		return true
	})
}

// Gin 上下文键名与公共 Cookie 名称常量。
const (
	CtxRequestID   = "request_id"      // 当前请求链路追踪 ID 的上下文键
	CtxTheme       = "theme"           // 当前页面明暗主题（light/dark）的上下文键
	CtxUser        = "current_user"    // 当前已登录用户对象的上下文键
	CtxCSRFToken   = "csrf_token"      // 当前请求防伪令牌的上下文键
	CookieTheme    = "kubbs_theme"     // 保存用户明暗主题偏好的 Cookie 名
	CookieCSRF     = "kubbs_csrf"      // 保存 CSRF 防伪令牌的 Cookie 名
	CookieFlashTip = "kubbs_flash_tip" // 保存重定向一次性提示消息的 Cookie 名
)

// randomHex 生成指定字节长度的随机十六进制字符串。
func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// StaticSecurityHeaders 为用户上传静态资源附加沙箱 CSP 与禁止 MIME 嗅探响应头，并在自定义上传目录时直接映射读取。
func StaticSecurityHeaders(uploadDir string) gin.HandlerFunc {
	defaultDir := filepath.Clean(filepath.Join("web", "static", "uploads"))
	cleanCustom := filepath.Clean(strings.TrimSpace(uploadDir))
	useCustomFS := cleanCustom != "." && cleanCustom != "" && cleanCustom != defaultDir
	var customHandler http.Handler
	if useCustomFS {
		customHandler = http.StripPrefix("/static/uploads", http.FileServer(http.Dir(cleanCustom)))
	}

	return func(c *gin.Context) {
		cleanPath := path.Clean("/" + c.Request.URL.Path)
		if cleanPath == "/static/uploads" || strings.HasPrefix(cleanPath, "/static/uploads/") {
			c.Header("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; sandbox")
			c.Header("X-Content-Type-Options", "nosniff")
			if useCustomFS {
				req := c.Request.Clone(c.Request.Context())
				req.URL.Path = cleanPath
				customHandler.ServeHTTP(c.Writer, req)
				c.Abort()
				return
			}
		}
		c.Next()
	}
}

// RequestID 为每个请求注入或透传 X-Request-ID 追踪标识。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		rid := c.GetHeader("X-Request-ID")
		if rid == "" {
			rid = randomHex(8)
		}
		c.Set(CtxRequestID, rid)
		c.Header("X-Request-ID", rid)
		c.Next()
	}
}

// SlogAccess 使用 slog 记录每次 HTTP 请求的结构化访问日志。
func SlogAccess() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		slog.Info("http_request",
			"request_id", c.GetString(CtxRequestID),
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency_ms", time.Since(start).Milliseconds(),
			"ip", c.ClientIP(),
		)
	}
}

// Theme 从 Cookie 读取界面主题配置并写入请求上下文。
func Theme() gin.HandlerFunc {
	return func(c *gin.Context) {
		theme, err := c.Cookie(CookieTheme)
		if err != nil || (theme != "dark" && theme != "light") {
			theme = "light"
		}
		c.Set(CtxTheme, theme)
		c.Next()
	}
}

// Session 解析用户会话 Cookie 注入当前用户并节流更新在线活跃状态；会话失效或封禁时自动清理 Cookie。
func Session(authSvc *service.AuthService, rdb *redis.Client, cookieName string, secureCookie bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if sid, err := c.Cookie(cookieName); err == nil && sid != "" && authSvc != nil {
			if user, err := authSvc.GetUserBySession(c.Request.Context(), sid); err == nil && user != nil {
				c.Set(CtxUser, user)
				touchOnlineMember(c, rdb, fmt.Sprintf("u:%d", user.ID))
			} else {
				c.SetCookie(cookieName, "", -1, "/", "", secureCookie, true)
				touchOnlineMember(c, rdb, "ip:"+c.ClientIP())
			}
		} else {
			touchOnlineMember(c, rdb, "ip:"+c.ClientIP())
		}
		c.Next()
	}
}

// CSRF 签发并校验非安全 HTTP 方法的 CSRF 令牌。
func CSRF(secure bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(CookieCSRF)
		if err != nil || len(token) < 16 {
			token = randomHex(16)
			c.SetSameSite(http.SameSiteLaxMode)
			c.SetCookie(CookieCSRF, token, 86400*7, "/", "", secure, false)
		}
		c.Set(CtxCSRFToken, token)

		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && c.Request.Method != http.MethodOptions {
			headerToken := c.GetHeader("X-CSRF-Token")
			if headerToken == "" {
				headerToken = c.PostForm("csrf_token")
			}
			if headerToken == "" || headerToken != token {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
					"code":    40301,
					"message": "CSRF 校验失败，请刷新页面重试",
				})
				return
			}
		}
		c.Next()
	}
}

// RateLimit 基于 Redis 原子脚本在固定时间窗口内对指定操作执行请求限流。
func RateLimit(rdb *redis.Client, action string, maxReq int64, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if rdb == nil {
			c.Next()
			return
		}
		identity := c.ClientIP()
		if u := CurrentUser(c); u != nil {
			identity = fmt.Sprintf("u%d", u.ID)
		}
		key := fmt.Sprintf("kubbs:rl:%s:%s", action, identity)
		count, err := rateLimitScript.Run(c.Request.Context(), rdb, []string{key}, window.Milliseconds()).Int64()
		if err == nil && count > maxReq {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"code":    42901,
				"message": "操作过于频繁，请稍后再试",
			})
			return
		}
		c.Next()
	}
}

// RequireAuthAPI 拦截未登录或已封禁的 API 请求并返回相应状态码。
func RequireAuthAPI() gin.HandlerFunc {
	return func(c *gin.Context) {
		u := CurrentUser(c)
		if u == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":    40101,
				"message": "请先登录后再进行操作",
			})
			return
		}
		if u.IsBanned() {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    40301,
				"message": "账号已被封禁",
			})
			return
		}
		c.Next()
	}
}

// RequireActiveUserAPI 拦截禁言或封禁用户的发言/编辑/私信类 API 请求。
func RequireActiveUserAPI() gin.HandlerFunc {
	return func(c *gin.Context) {
		u := CurrentUser(c)
		if u == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":    40101,
				"message": "请先登录后再进行操作",
			})
			return
		}
		if u.IsBanned() {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    40301,
				"message": "账号已被封禁",
			})
			return
		}
		if u.IsMuted() {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    40302,
				"message": "当前账号处于禁言状态，暂不可发表或修改内容",
			})
			return
		}
		c.Next()
	}
}

// RequirePermAPI 校验当前用户是否具备指定 API 权限节点。
func RequirePermAPI(rbac *service.RBACService, permCode string) gin.HandlerFunc {
	return func(c *gin.Context) {
		u := CurrentUser(c)
		if u == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":    40101,
				"message": "请先登录后再进行操作",
			})
			return
		}
		if !rbac.HasPermission(c.Request.Context(), u, permCode) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    40301,
				"message": fmt.Sprintf("缺少权限节点 [%s]，无法执行此操作", permCode),
			})
			return
		}
		c.Next()
	}
}

// RequirePermPage 校验页面访问权限，未登录时跳转登录页，无权限时调用回调处理。
func RequirePermPage(rbac *service.RBACService, permCode string, onForbidden func(*gin.Context, string)) gin.HandlerFunc {
	return func(c *gin.Context) {
		u := CurrentUser(c)
		if u == nil {
			c.Redirect(http.StatusFound, "/auth?redirect="+url.QueryEscape(c.Request.URL.RequestURI()))
			c.Abort()
			return
		}
		if !rbac.HasPermission(c.Request.Context(), u, permCode) {
			onForbidden(c, permCode)
			c.Abort()
			return
		}
		c.Next()
	}
}

// CurrentUser 从 Gin 上下文中提取当前已登录的用户对象。
func CurrentUser(c *gin.Context) *model.User {
	val, exists := c.Get(CtxUser)
	if !exists {
		return nil
	}
	u, _ := val.(*model.User)
	return u
}
