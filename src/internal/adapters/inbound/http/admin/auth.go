package admin

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	adminpages "aman/internal/adapters/inbound/http/pages/admin"

	"github.com/gin-gonic/gin"
)

const (
	adminCookieName  = "aman_admin"
	adminSessionTTL  = 12 * time.Hour
	maxAdminSessions = 1024
)

// adminUsername is the single super-admin account. Deployments should set
// ADMIN_USERNAME and a strong ADMIN_PASSWORD in the environment.
func adminUsername() string {
	if value := strings.TrimSpace(os.Getenv("ADMIN_USERNAME")); value != "" {
		return value
	}
	return "admin"
}

func adminPassword() string {
	return os.Getenv("ADMIN_PASSWORD")
}

type adminSessions struct {
	mu      sync.Mutex
	expires map[string]time.Time
}

func (s *adminSessions) start(now time.Time, previous string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.expires, previous)
	for token, expires := range s.expires {
		if !expires.After(now) {
			delete(s.expires, token)
		}
	}
	if len(s.expires) >= maxAdminSessions {
		return "", false
	}

	token := rand.Text()
	s.expires[token] = now.Add(adminSessionTTL)
	return token, true
}

func (s *adminSessions) active(token string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.expires[token].After(now)
}

func (s *adminSessions) end(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.expires, token)
}

func adminRequestProtection() gin.HandlerFunc {
	protection := http.NewCrossOriginProtection()
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if err := protection.Check(c.Request); err != nil {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Next()
	}
}

// LoginPage renders the standalone login screen.
func (h *AdminHandler) LoginPage(c *gin.Context) {
	if h.authenticated(c) {
		c.Redirect(http.StatusFound, "/admin")
		return
	}
	c.Header("Content-Type", "text/html; charset=utf-8")
	if err := adminpages.AdminLogin(c.Query("error")).Render(c.Request.Context(), c.Writer); err != nil {
		redirectNotFound(c)
	}
}

// Login verifies the admin credentials and starts an admin session.
func (h *AdminHandler) Login(c *gin.Context) {
	if !h.loginLimiter.Allow(c.ClientIP()) {
		c.Header("Retry-After", "300")
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Status(http.StatusTooManyRequests)
		_ = adminpages.AdminLogin("تلاش‌های ورود بیش از حد مجاز است. کمی بعد دوباره امتحان کنید.").Render(c.Request.Context(), c.Writer)
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
	username := strings.TrimSpace(c.PostForm("username"))
	password := c.PostForm("password")
	expected := adminPassword()

	userOK := equalCredential(username, adminUsername())
	passOK := equalCredential(password, expected)
	if !userOK || !passOK || expected == "" {
		c.Redirect(http.StatusFound, "/admin/login?error="+url.QueryEscape("نام کاربری یا رمز عبور نادرست است."))
		return
	}

	now := time.Now()
	previous, _ := c.Cookie(adminCookieName)
	token, ok := h.adminSessions.start(now, previous)
	if !ok {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     adminCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(adminSessionTTL.Seconds()),
		Expires:  now.Add(adminSessionTTL),
		HttpOnly: true,
		Secure:   secureRequest(c),
		SameSite: http.SameSiteStrictMode,
	})
	c.Redirect(http.StatusFound, "/admin")
}

// Logout revokes the session and clears the admin cookie.
func (h *AdminHandler) Logout(c *gin.Context) {
	if token, err := c.Cookie(adminCookieName); err == nil {
		h.adminSessions.end(token)
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     adminCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   secureRequest(c),
		SameSite: http.SameSiteStrictMode,
	})
	c.Redirect(http.StatusFound, "/admin/login")
}

// RequireAdminAuth protects every admin route except the login screen.
func (h *AdminHandler) RequireAdminAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.authenticated(c) {
			c.Next()
			return
		}
		c.Redirect(http.StatusFound, "/admin/login")
		c.Abort()
	}
}

func (h *AdminHandler) authenticated(c *gin.Context) bool {
	token, err := c.Cookie(adminCookieName)
	return err == nil && adminPassword() != "" && h.adminSessions.active(token, time.Now())
}

func equalCredential(input, expected string) bool {
	a := sha256.Sum256([]byte(input))
	b := sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

func secureRequest(c *gin.Context) bool {
	return c.Request.TLS != nil || os.Getenv("APP_ENV") == "production" ||
		strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}
