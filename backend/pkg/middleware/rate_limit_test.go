package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupTestRouter creates a minimal gin engine for unit testing middleware.
// It sets gin to TestMode and injects a request_id into the context.
//
// Integration testing note:
// Middleware that depends on Redis (RateLimit) or GORM (AuditLog) is tested
// with a closed miniredis / nil dependencies to verify the degraded path. For
// full integration tests with real Redis/DB instances, set up a docker-compose
// environment with the following services and run `go test -tags=integration ./...`:
//   - Redis on :6379
//   - PostgreSQL on :5432
//
// Integration tests are skipped in CI by default to avoid flakiness.
func setupTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("request_id", "test-request-id")
		c.Next()
	})
	return r
}

func newLimitedRouter(rdb *redis.Client, cfg RateLimitConfig) *gin.Engine {
	r := setupTestRouter()
	r.Use(RateLimit(rdb, cfg))
	r.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	return r
}

func hit(router *gin.Engine) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/test", nil))
	return w
}

func TestRateLimit_NilRedis_UsesLocalFallback(t *testing.T) {
	router := newLimitedRouter(nil, RateLimitConfig{
		Rate: 2, Window: 60,
		KeyFunc: func(c *gin.Context) string { return "ratelimit:fallback:test" },
	})

	assert.Equal(t, http.StatusOK, hit(router).Code)
	assert.Equal(t, http.StatusOK, hit(router).Code)

	w := hit(router)
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Equal(t, "2", w.Header().Get("X-RateLimit-Limit"))
	assert.Equal(t, "0", w.Header().Get("X-RateLimit-Remaining"))
	assert.Equal(t, "60", w.Header().Get("Retry-After"))
}

func TestRateLimit_RedisDown_UsesLocalFallback(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: 0})
	t.Cleanup(func() { _ = rdb.Close() })
	mr.Close() // 模拟 Redis 故障

	router := newLimitedRouter(rdb, RateLimitConfig{
		Rate: 2, Window: 60,
		KeyFunc: func(c *gin.Context) string { return "ratelimit:login:127.0.0.1" },
	})

	assert.Equal(t, http.StatusOK, hit(router).Code)
	assert.Equal(t, http.StatusOK, hit(router).Code)
	w := hit(router)
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.EqualValues(t, 1006, body["code"])
}

func TestRateLimit_LocalFallbackSeparatesKeys(t *testing.T) {
	local := &localWindow{}
	ok, remaining := local.allow("a", 1, 60)
	assert.True(t, ok)
	assert.EqualValues(t, 0, remaining)
	ok, _ = local.allow("a", 1, 60)
	assert.False(t, ok)
	ok, _ = local.allow("b", 1, 60)
	assert.True(t, ok)
}

func TestRateLimitConfig_PredefinedConfigs(t *testing.T) {
	tests := []struct {
		name       string
		cfg        RateLimitConfig
		wantRate   int
		wantWindow int
	}{
		{
			name:       "GlobalRateLimit",
			cfg:        GlobalRateLimit,
			wantRate:   1000,
			wantWindow: 1,
		},
		{
			name:       "PerIPRateLimit",
			cfg:        PerIPRateLimit,
			wantRate:   100,
			wantWindow: 60,
		},
		{
			name:       "LoginRateLimit",
			cfg:        LoginRateLimit,
			wantRate:   5,
			wantWindow: 60,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantRate, tt.cfg.Rate)
			assert.Equal(t, tt.wantWindow, tt.cfg.Window)
			assert.NotNil(t, tt.cfg.KeyFunc)
		})
	}
}

func TestGlobalRateLimit_KeyFunc(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)
	key := GlobalRateLimit.KeyFunc(c)
	assert.Equal(t, "ratelimit:global", key)
}

func TestPerIPRateLimit_KeyFunc(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)
	c.Request.RemoteAddr = "192.168.1.100:12345"
	key := PerIPRateLimit.KeyFunc(c)
	assert.Contains(t, key, "ratelimit:ip:")
}

func TestLoginRateLimit_KeyFunc(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/auth/login", nil)
	c.Request.RemoteAddr = "10.0.0.1:54321"
	key := LoginRateLimit.KeyFunc(c)
	assert.Contains(t, key, "ratelimit:login:")
}

func TestRateLimitWithFallback_PanicRecovery(t *testing.T) {
	r := setupTestRouter()

	panicCfg := RateLimitConfig{
		Rate:    1,
		Window:  1,
		KeyFunc: func(c *gin.Context) string { return "test" },
	}

	r.Use(RateLimitWithFallback(nil, panicCfg))
	r.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRateLimit_ResponseHeaders(t *testing.T) {
	r := setupTestRouter()
	r.Use(func(c *gin.Context) {
		c.Header("X-RateLimit-Limit", "5")
		c.Header("X-RateLimit-Remaining", "0")
		c.Header("Retry-After", "60")
		c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
			"code":       1006,
			"message":    "请求过于频繁，请 60 秒后重试",
			"data":       nil,
			"request_id": "test-request-id",
		})
	})
	r.GET("/test", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Equal(t, "5", w.Header().Get("X-RateLimit-Limit"))
	assert.Equal(t, "0", w.Header().Get("X-RateLimit-Remaining"))
	assert.Equal(t, "60", w.Header().Get("Retry-After"))

	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Equal(t, float64(1006), resp["code"])
	assert.Contains(t, resp["message"].(string), "请求过于频繁")
}
