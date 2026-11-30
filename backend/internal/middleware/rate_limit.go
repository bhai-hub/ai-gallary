package middleware

import (
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type bucket struct {
	tokens     float64
	lastRefill time.Time
}

// RateLimiter provides lightweight, dependency-free token-bucket throttling keyed by user ID or client IP.
type RateLimiter struct {
	mu           sync.Mutex
	buckets      map[string]*bucket
	ratePerSec   float64
	burst        float64
	maxBuckets   int
	lastCleanup  time.Time
	cleanupAfter time.Duration
	now          func() time.Time
}

// NewRateLimiter constructs a token-bucket rate limiter from requests-per-minute and burst capacity.
func NewRateLimiter(requestsPerMinute, burst int) *RateLimiter {
	if requestsPerMinute <= 0 {
		requestsPerMinute = 60
	}
	if burst <= 0 {
		burst = 10
	}

	return &RateLimiter{
		buckets:      make(map[string]*bucket),
		ratePerSec:   float64(requestsPerMinute) / 60.0,
		burst:        float64(burst),
		maxBuckets:   10000,
		lastCleanup:  time.Now(),
		cleanupAfter: 5 * time.Minute,
		now:          time.Now,
	}
}

// Middleware enforces per-client rate limiting and sets X-RateLimit-Remaining headers.
func (rl *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		key := clientKey(c)
		allowed, remaining := rl.allow(key)

		c.Writer.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		if !allowed {
			c.Writer.Header().Set("Retry-After", "1")
			RespondError(c, TooManyRequests("Too many requests. Please slow down and try again shortly."))
			return
		}

		c.Next()
	}
}

func (rl *RateLimiter) allow(key string) (bool, int) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.now()
	if now.Sub(rl.lastCleanup) >= rl.cleanupAfter || len(rl.buckets) >= rl.maxBuckets {
		rl.evictStale(now)
	}

	b, exists := rl.buckets[key]
	if !exists {
		b = &bucket{
			tokens:     rl.burst,
			lastRefill: now,
		}
		rl.buckets[key] = b
	}

	elapsed := now.Sub(b.lastRefill).Seconds()
	if elapsed > 0 {
		b.tokens = math.Min(rl.burst, b.tokens+elapsed*rl.ratePerSec)
		b.lastRefill = now
	}

	if b.tokens < 1.0 {
		return false, 0
	}

	b.tokens -= 1.0
	return true, int(math.Floor(b.tokens))
}

func (rl *RateLimiter) evictStale(now time.Time) {
	for k, b := range rl.buckets {
		if now.Sub(b.lastRefill) >= rl.cleanupAfter {
			delete(rl.buckets, k)
		}
	}
	rl.lastCleanup = now
}

func clientKey(c *gin.Context) string {
	if uid, ok := c.Get("user_id"); ok {
		if uidStr, ok := uid.(string); ok && uidStr != "" {
			return "uid:" + uidStr
		}
	}
	return "ip:" + c.ClientIP()
}
