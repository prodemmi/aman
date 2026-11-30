package middleware

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// RateLimiter is a small in-memory fixed-window limiter. It is enough to blunt
// credential and OTP brute-force attempts on a single instance; a multi-instance
// deployment should replace it with a shared store (Redis).
type RateLimiter struct {
	mu        sync.Mutex
	hits      map[string]*rateBucket
	limit     int
	window    time.Duration
	now       func() time.Time
	nextSweep time.Time
}

type rateBucket struct {
	count int
	reset time.Time
}

// NewRateLimiter allows limit requests per key in each window.
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	if limit < 1 {
		limit = 1
	}
	if window <= 0 {
		window = time.Minute
	}
	return &RateLimiter{
		hits:   make(map[string]*rateBucket),
		limit:  limit,
		window: window,
		now:    time.Now,
	}
}

const maxRateBuckets = 65536

// Allow reports whether key is still inside its current window.
func (l *RateLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if !now.Before(l.nextSweep) {
		l.nextSweep = now.Add(time.Second)
		for k, bucket := range l.hits {
			if !now.Before(bucket.reset) {
				delete(l.hits, k)
			}
		}
	}

	bucket := l.hits[key]
	if bucket == nil || !now.Before(bucket.reset) {
		if bucket == nil && len(l.hits) >= maxRateBuckets {
			return false
		}
		l.hits[key] = &rateBucket{count: 1, reset: now.Add(l.window)}
		return true
	}
	if bucket.count >= l.limit {
		return false
	}
	bucket.count++
	return true
}

// Middleware rejects requests over the limit with HTTP 429.
func (l *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !l.Allow(c.ClientIP()) {
			c.Header("Retry-After", strconv.Itoa(int(l.window.Seconds())))
			c.AbortWithStatus(http.StatusTooManyRequests)
			return
		}
		c.Next()
	}
}
