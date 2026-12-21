package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"kubbsv2/internal/model"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestCSRFMiddleware(t *testing.T) {
	r := gin.New()
	r.Use(CSRF(false))
	r.GET("/form", func(c *gin.Context) {
		c.String(http.StatusOK, c.GetString(CtxCSRFToken))
	})
	r.POST("/submit", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// 1. GET issues CSRF cookie
	wGet := httptest.NewRecorder()
	reqGet := httptest.NewRequest(http.MethodGet, "/form", nil)
	r.ServeHTTP(wGet, reqGet)
	if wGet.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET, got %d", wGet.Code)
	}
	token := wGet.Body.String()
	if len(token) < 16 {
		t.Fatalf("expected csrf token >= 16 chars, got %q", token)
	}

	// 2. POST without token is rejected with 403
	wNoToken := httptest.NewRecorder()
	reqNoToken := httptest.NewRequest(http.MethodPost, "/submit", nil)
	reqNoToken.AddCookie(&http.Cookie{Name: "kubbs_csrf", Value: token})
	r.ServeHTTP(wNoToken, reqNoToken)
	if wNoToken.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without X-CSRF-Token, got %d", wNoToken.Code)
	}

	// 3. POST with matching cookie + X-CSRF-Token succeeds
	wValid := httptest.NewRecorder()
	reqValid := httptest.NewRequest(http.MethodPost, "/submit", nil)
	reqValid.AddCookie(&http.Cookie{Name: "kubbs_csrf", Value: token})
	reqValid.Header.Set("X-CSRF-Token", token)
	r.ServeHTTP(wValid, reqValid)
	if wValid.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid X-CSRF-Token, got %d", wValid.Code)
	}
}

func TestRequireActiveUserAPI(t *testing.T) {
	cases := []struct {
		name       string
		user       *model.User
		wantStatus int
	}{
		{"unauthenticated", nil, http.StatusUnauthorized},
		{"banned_user", &model.User{ID: 1, Status: model.UserStatusBanned}, http.StatusForbidden},
		{"muted_user", &model.User{ID: 2, Status: model.UserStatusMuted}, http.StatusForbidden},
		{"normal_user", &model.User{ID: 3, Status: model.UserStatusNormal}, http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(func(c *gin.Context) {
				if tc.user != nil {
					c.Set(CtxUser, tc.user)
				}
				c.Next()
			})
			r.POST("/speak", RequireActiveUserAPI(), func(c *gin.Context) {
				c.JSON(http.StatusOK, gin.H{"ok": true})
			})

			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/speak", nil)
			r.ServeHTTP(w, req)
			if w.Code != tc.wantStatus {
				t.Fatalf("case %s: want status %d, got %d (%s)", tc.name, tc.wantStatus, w.Code, w.Body.String())
			}
		})
	}
}

func TestStaticSecurityHeaders(t *testing.T) {
	r := gin.New()
	r.Use(StaticSecurityHeaders(""))
	r.GET("/static/uploads/test.svg", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/static/css/forum.css", func(c *gin.Context) { c.Status(http.StatusOK) })

	wUpload := httptest.NewRecorder()
	r.ServeHTTP(wUpload, httptest.NewRequest(http.MethodGet, "/static/uploads/test.svg", nil))
	if csp := wUpload.Header().Get("Content-Security-Policy"); csp == "" {
		t.Fatal("expected sandbox CSP header on /static/uploads/ response")
	}
	if nosniff := wUpload.Header().Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Fatalf("expected nosniff header, got %q", nosniff)
	}

	wTraversal := httptest.NewRecorder()
	r.ServeHTTP(wTraversal, httptest.NewRequest(http.MethodGet, "/static/css/../uploads/test.svg", nil))
	if csp := wTraversal.Header().Get("Content-Security-Policy"); csp == "" {
		t.Fatal("expected sandbox CSP header on non-canonical /static/css/../uploads/ response")
	}
	if nosniff := wTraversal.Header().Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Fatalf("expected nosniff header on non-canonical path, got %q", nosniff)
	}

	wCSS := httptest.NewRecorder()
	r.ServeHTTP(wCSS, httptest.NewRequest(http.MethodGet, "/static/css/forum.css", nil))
	if csp := wCSS.Header().Get("Content-Security-Policy"); csp != "" {
		t.Fatalf("did not expect upload CSP header on /static/css/, got %q", csp)
	}
}
