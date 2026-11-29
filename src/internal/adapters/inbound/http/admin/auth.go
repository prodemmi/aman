package admin

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	adminpages "aman/internal/adapters/inbound/http/pages/admin"

	"github.com/gin-gonic/gin"
)

const (
	adminCookieName = "aman_admin"
	adminSessionTTL = 12 * time.Hour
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

func adminSecret() []byte {
	return []byte(os.Getenv("APP_SECRET"))
}

// LoginPage renders the standalone login screen.
func (h AdminHandler) LoginPage(c *gin.Context) {
	if h.authenticated(c) {
		c.Redirect(http.StatusFound, "/admin")
		return
	}
	c.Header("Content-Type", "text/html; charset=utf-8")
	if err := adminpages.AdminLogin(c.Query("error")).Render(c.Request.Context(), c.Writer); err != nil {
		redirectNotFound(c)
	}
}

// Login verifies the admin credentials and sets a signed session cookie.
func (h AdminHandler) Login(c *gin.Context) {
	if !h.loginLimiter.Allow(c.ClientIP()) {
		c.Redirect(http.StatusFound, "/admin/login?error="+url.QueryEscape("تلاش‌های ورود بیش از حد مجاز است. کمی بعد دوباره امتحان کنید."))
		return
	}

	username := strings.TrimSpace(c.PostForm("username"))
	password := c.PostForm("password")
	expected := adminPassword()

	if expected == "" {
		c.Redirect(http.StatusFound, "/admin/login?error="+url.QueryEscape("رمز عبور مدیر پیکربندی نشده است."))
		return
	}
	userOK := subtle.ConstantTimeCompare([]byte(username), []byte(adminUsername())) == 1
	passOK := subtle.ConstantTimeCompare([]byte(password), []byte(expected)) == 1
	if !userOK || !passOK || len(adminSecret()) == 0 {
		c.Redirect(http.StatusFound, "/admin/login?error="+url.QueryEscape("نام کاربری یا رمز عبور نادرست است."))
		return
	}

	expires := time.Now().Add(adminSessionTTL)
	token := signAdminToken(username, expires)
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     adminCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(adminSessionTTL.Seconds()),
		Expires:  expires,
		HttpOnly: true,
		Secure:   secureRequest(c),
		SameSite: http.SameSiteLaxMode,
	})
	c.Redirect(http.StatusFound, "/admin")
}

// Logout clears the admin cookie.
func (h AdminHandler) Logout(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     adminCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   secureRequest(c),
		SameSite: http.SameSiteLaxMode,
	})
	c.Redirect(http.StatusFound, "/admin/login")
}

// RequireAdminAuth protects every admin route except the login screen.
func (h AdminHandler) RequireAdminAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.authenticated(c) {
			c.Next()
			return
		}
		c.Redirect(http.StatusFound, "/admin/login")
		c.Abort()
	}
}

func (h AdminHandler) authenticated(c *gin.Context) bool {
	raw, err := c.Cookie(adminCookieName)
	if err != nil || raw == "" || len(adminSecret()) == 0 {
		return false
	}
	username, expires, ok := verifyAdminToken(raw)
	if !ok || !expires.After(time.Now()) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(username), []byte(adminUsername())) == 1
}

func signAdminToken(username string, expires time.Time) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(username + "|" + strconv.FormatInt(expires.Unix(), 10)))
	mac := hmac.New(sha256.New, adminSecret())
	mac.Write([]byte(payload))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + signature
}

func verifyAdminToken(raw string) (string, time.Time, bool) {
	parts := strings.Split(raw, ".")
	if len(parts) != 2 {
		return "", time.Time{}, false
	}
	mac := hmac.New(sha256.New, adminSecret())
	mac.Write([]byte(parts[0]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(parts[1]), []byte(expected)) != 1 {
		return "", time.Time{}, false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", time.Time{}, false
	}
	fields := strings.SplitN(string(decoded), "|", 2)
	if len(fields) != 2 {
		return "", time.Time{}, false
	}
	unix, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return "", time.Time{}, false
	}
	return fields[0], time.Unix(unix, 0), true
}

func secureRequest(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}
