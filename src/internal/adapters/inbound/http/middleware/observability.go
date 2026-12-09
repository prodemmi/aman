package middleware

import (
	"strconv"
	"time"

	"aman/internal/monitoring"

	"github.com/getsentry/sentry-go"
	"github.com/gin-gonic/gin"
)

// Sentry attaches a Sentry hub to each request and reports panics. It should
// run after gin.Recovery (gin.Default provides it) so it can repanic for the
// standard 500 response.
func Sentry() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !monitoring.Enabled() {
			c.Next()
			return
		}
		hub := sentry.CurrentHub().Clone()
		hub.Scope().SetRequest(c.Request)
		ctx := sentry.SetHubOnContext(c.Request.Context(), hub)
		c.Request = c.Request.WithContext(ctx)
		defer func() {
			if v := recover(); v != nil {
				hub.RecoverWithContext(c.Request.Context(), v)
				panic(v)
			}
		}()
		c.Next()
		// Capture explicit 5xx responses that weren't reported as exceptions.
		if c.Writer.Status() >= 500 && len(c.Errors) > 0 {
			for _, e := range c.Errors {
				hub.CaptureException(e.Err)
			}
		}
	}
}

// Metrics records HTTP request count and duration.
func Metrics() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		defer func() {
			if !monitoring.Enabled() {
				return
			}
			route := c.FullPath()
			if route == "" {
				route = "unmatched"
			}
			attrs := map[string]string{
				"method": c.Request.Method,
				"route":  route,
				"status": strconv.Itoa(c.Writer.Status()),
			}
			monitoring.Count("aman.http.requests", attrs)
			monitoring.Distribution("aman.http.request.duration_seconds", time.Since(start).Seconds(), attrs)
			if c.Writer.Status() >= 500 {
				monitoring.Count("aman.http.server_errors", attrs)
			}
		}()
		c.Next()
	}
}
