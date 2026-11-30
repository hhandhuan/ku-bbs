package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"kubbsv2/internal/model"
	"kubbsv2/internal/service"
)

const (
	CtxRequestID = "request_id"
	CtxTheme     = "theme"
	CtxUser      = "current_user"
	CtxCSRFToken = "csrf_token"
)

// randomHex 生成指定字节长度的随机十六进制字符串。
func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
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
		theme, err := c.Cookie("kubbs_theme")
		if err != nil || (theme != "dark" && theme != "light") {
			theme = "light"
		}
		c.Set(CtxTheme, theme)
		c.Next()
	}
}

// Session 解析用户会话 Cookie 注入当前用户并更新在线活跃状态。
func Session(authSvc *service.AuthService, rdb *redis.Client, cookieName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if sid, err := c.Cookie(cookieName); err == nil && sid != "" {
			if user, err := authSvc.GetUserBySession(c.Request.Context(), sid); err == nil && user != nil {
				c.Set(CtxUser, user)
				// Track active user in online ZSet
				_ = rdb.ZAdd(c.Request.Context(), "kubbs:online:users", redis.Z{
					Score:  float64(time.Now().Unix()),
					Member: fmt.Sprintf("u:%d", user.ID),
				}).Err()
			}
		} else {
			_ = rdb.ZAdd(c.Request.Context(), "kubbs:online:users", redis.Z{
				Score:  float64(time.Now().Unix()),
				Member: "ip:" + c.ClientIP(),
			}).Err()
		}
		c.Next()
	}
}

// CSRF 签发并校验非安全 HTTP 方法的 CSRF 令牌。
func CSRF(secure bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie("kubbs_csrf")
		if err != nil || len(token) < 16 {
			token = randomHex(16)
			c.SetSameSite(http.SameSiteLaxMode)
			c.SetCookie("kubbs_csrf", token, 86400*7, "/", "", secure, false)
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

// RateLimit 基于 Redis 固定时间窗口对指定操作执行请求限流。
func RateLimit(rdb *redis.Client, action string, maxReq int64, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		identity := c.ClientIP()
		if u := CurrentUser(c); u != nil {
			identity = fmt.Sprintf("u%d", u.ID)
		}
		key := fmt.Sprintf("kubbs:rl:%s:%s", action, identity)
		count, err := rdb.Incr(c.Request.Context(), key).Result()
		if err == nil {
			if count == 1 {
				_ = rdb.Expire(c.Request.Context(), key, window).Err()
			}
			if count > maxReq {
				c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
					"code":    42901,
					"message": "操作过于频繁，请稍后再试",
				})
				return
			}
		}
		c.Next()
	}
}

// RequireAuthAPI 拦截未登录的 API 请求并返回 401 JSON 响应。
func RequireAuthAPI() gin.HandlerFunc {
	return func(c *gin.Context) {
		if CurrentUser(c) == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":    40101,
				"message": "请先登录后再进行操作",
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
			c.Redirect(http.StatusFound, "/auth?redirect="+c.Request.URL.RequestURI())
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
