package middleware

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/Yogdunana/StarByte/backend/pkg/logger"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// RateLimitConfig defines the parameters for a fixed-window rate limiter.
//
//   - Rate:    maximum number of requests allowed within the window
//   - Window:  time window in seconds
//   - KeyFunc: function that generates the Redis key for rate limiting
type RateLimitConfig struct {
	Rate    int
	Window  int
	KeyFunc func(c *gin.Context) string
}

// Predefined rate limit configurations per Issue #14 requirements.
var (
	// GlobalRateLimit: 1000 req/s across the entire application.
	GlobalRateLimit = RateLimitConfig{
		Rate:   1000,
		Window: 1,
		KeyFunc: func(c *gin.Context) string {
			return "ratelimit:global"
		},
	}

	// PerIPRateLimit: 100 req/min per client IP.
	// Kept for #14 compatibility and tests. Live /api/v1 IP limiting uses
	// pkg/middleware/ratelimit token buckets (#75).
	PerIPRateLimit = RateLimitConfig{
		Rate:   100,
		Window: 60,
		KeyFunc: func(c *gin.Context) string {
			return "ratelimit:ip:" + c.ClientIP()
		},
	}

	// LoginRateLimit: 5 req/min for login endpoint (brute-force protection).
	LoginRateLimit = RateLimitConfig{
		Rate:   5,
		Window: 60,
		KeyFunc: func(c *gin.Context) string {
			return "ratelimit:login:" + c.ClientIP()
		},
	}
)

// fixedWindowScript is a Redis Lua script that implements a fixed-window
// counter rate limiter. It atomically increments a counter and returns the
// current count. If the counter exceeds the limit, it returns 0 (denied).
//
// Keys:
//
//	KEYS[1] = the rate limit key
//
// Args:
//
//	ARGV[1] = window in seconds
//	ARGV[2] = max requests in the window
//
// Returns:
//
//	{1, remaining}  if allowed (remaining = max - count)
//	{0, 0}          if denied
var fixedWindowScript = redis.NewScript(`
	local key = KEYS[1]
	local window = tonumber(ARGV[1])
	local max_req = tonumber(ARGV[2])

	local count = redis.call('INCR', key)
	if count == 1 then
		redis.call('EXPIRE', key, window)
	end

	if count > max_req then
		return {0, 0}
	end

	return {1, max_req - count}
`)

// RateLimit returns a gin middleware that enforces rate limiting using a Redis
// fixed-window counter. When Redis is missing, unavailable or returns an error,
// it degrades to an in-process fixed window instead of failing open, so login
// brute-force protection survives a Redis outage.
//
// The middleware sets the following response headers:
//   - X-RateLimit-Limit:     maximum requests in the window
//   - X-RateLimit-Remaining: remaining requests in the current window
//
// When the rate limit is exceeded, the middleware returns HTTP 429 with
// error code CodeTooManyReq (1006).
func RateLimit(rdb *redis.Client, cfg RateLimitConfig) gin.HandlerFunc {
	local := &localWindow{}
	return func(c *gin.Context) {
		key := cfg.KeyFunc(c)

		if rdb == nil {
			// No Redis: keep the same policy per instance instead of disabling it.
			applyLocalRateLimit(c, local, key, cfg)
			return
		}

		result, err := fixedWindowScript.Run(context.Background(), rdb,
			[]string{key},
			cfg.Window, cfg.Rate,
		).Result()

		if err != nil {
			// Redis error: degrade to the in-process window so brute-force
			// attempts are still bounded while Redis is down.
			logger.Warn("rate limit: redis error, using local fallback",
				zap.String("key", key),
				zap.Error(err),
			)
			applyLocalRateLimit(c, local, key, cfg)
			return
		}

		vals, ok := result.([]interface{})
		if !ok || len(vals) < 2 {
			logger.Warn("rate limit: unexpected redis script result",
				zap.Any("result", result),
			)
			applyLocalRateLimit(c, local, key, cfg)
			return
		}

		allowed, _ := vals[0].(int64)
		remaining, _ := vals[1].(int64)

		writeRateLimitHeaders(c, cfg.Rate, remaining)
		if allowed == 0 {
			writeTooManyRequests(c, cfg.Window)
			return
		}

		c.Next()
	}
}

func writeRateLimitHeaders(c *gin.Context, limit int, remaining int64) {
	c.Header("X-RateLimit-Limit", strconv.Itoa(limit))
	c.Header("X-RateLimit-Remaining", strconv.FormatInt(remaining, 10))
}

func writeTooManyRequests(c *gin.Context, window int) {
	c.Header("Retry-After", strconv.Itoa(window))
	c.AbortWithStatusJSON(http.StatusTooManyRequests, response.Response{
		Code:      response.CodeTooManyReq,
		Message:   fmt.Sprintf("请求过于频繁，请 %d 秒后重试", window),
		Data:      nil,
		RequestID: c.GetString("request_id"),
		Timestamp: time.Now().Unix(),
	})
}

// localWindow is a per-process fixed-window counter used when Redis cannot
// answer. It only bounds traffic hitting this instance, which is enough to keep
// credential stuffing costly during a Redis outage.
type localWindow struct {
	mu     sync.Mutex
	start  int64
	counts map[string]int
}

func (l *localWindow) allow(key string, rate, windowSec int) (bool, int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now().Unix()
	start := now - now%int64(windowSec)
	if l.counts == nil || l.start != start {
		l.start = start
		l.counts = make(map[string]int)
	}
	l.counts[key]++
	n := l.counts[key]
	if n > rate {
		return false, 0
	}
	return true, int64(rate - n)
}

func applyLocalRateLimit(c *gin.Context, l *localWindow, key string, cfg RateLimitConfig) {
	window := cfg.Window
	if window <= 0 {
		window = 60
	}
	rate := cfg.Rate
	if rate <= 0 {
		rate = 1
	}
	allowed, remaining := l.allow(key, rate, window)
	writeRateLimitHeaders(c, rate, remaining)
	if !allowed {
		writeTooManyRequests(c, window)
		return
	}
	c.Next()
}

// RateLimitWithFallback returns a middleware that applies rate limiting
// with a fallback to fail open. This is a convenience wrapper that
// recovers from panics in the rate limiter.
func RateLimitWithFallback(rdb *redis.Client, cfg RateLimitConfig) gin.HandlerFunc {
	limiter := RateLimit(rdb, cfg)
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				logger.Warn("rate limit: panic recovered, failing open",
					zap.Any("error", r),
				)
				c.Next()
			}
		}()
		limiter(c)
	}
}
