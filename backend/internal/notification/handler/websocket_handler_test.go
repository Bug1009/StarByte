package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	notifService "github.com/Yogdunana/StarByte/backend/internal/notification/service"
	"github.com/Yogdunana/StarByte/backend/pkg/config"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNotificationWSRejectsCrossOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.JWTConfig{Secret: "notification-ws-test-secret", Issuer: "starbyte", AccessTokenExp: 3600}
	token, _, err := auth.GenerateAccessToken(uuid.NewString(), "u", nil, nil, cfg)
	require.NoError(t, err)

	h := NewWSHandler(notifService.NewHub(), cfg, []string{"https://starbyte.smbu.edu.cn"})
	r := gin.New()
	RegisterWSRoute(r, h)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	u := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/notifications"
	dialer := websocket.Dialer{Subprotocols: []string{wsTokenSubprotocol, token}}
	_, resp, err := dialer.Dial(u, http.Header{"Origin": []string{"https://evil.example"}})
	require.Error(t, err)
	require.NotNil(t, resp)
	t.Cleanup(func() { _ = resp.Body.Close() })
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func TestExtractWSTokenSubprotocol(t *testing.T) {
	gin.SetMode(gin.TestMode)
	extract := func(target string, setHeader func(http.Header)) string {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, target, nil)
		if setHeader != nil {
			setHeader(c.Request.Header)
		}
		return extractWSToken(c)
	}

	assert.Equal(t, "abc.def", extract("/ws/notifications", func(h http.Header) {
		h.Set("Sec-WebSocket-Protocol", wsTokenSubprotocol+", abc.def")
	}))
	assert.Equal(t, "", extract("/ws/notifications", func(h http.Header) {
		h.Set("Sec-WebSocket-Protocol", "other.v1, abc.def")
	}))
	assert.Equal(t, "", extract("/ws/notifications?token=abc.def", nil))
	assert.Equal(t, "abc.def", extract("/ws/notifications", func(h http.Header) {
		h.Set("Authorization", "Bearer abc.def")
	}))
}

func TestNotificationWSRejectsQueryToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.JWTConfig{Secret: "notification-ws-test-secret", Issuer: "starbyte", AccessTokenExp: 3600}
	token, _, err := auth.GenerateAccessToken(uuid.NewString(), "u", nil, nil, cfg)
	require.NoError(t, err)

	h := NewWSHandler(nil, cfg, nil)
	r := gin.New()
	RegisterWSRoute(r, h)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ws/notifications?token="+token, nil))
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestCheckWSOrigin(t *testing.T) {
	prodAllowed := map[string]bool{
		"https://starbyte.smbu.edu.cn": true,
		"https://starbyte.com":         true,
	}

	tests := []struct {
		name    string
		allowed map[string]bool
		origin  string
		host    string
		want    bool
	}{
		{
			name:    "intranet IP origin matches Host",
			allowed: prodAllowed,
			origin:  "http://10.100.13.17",
			host:    "10.100.13.17",
			want:    true,
		},
		{
			name:    "intranet IP origin matches Host ignoring proxy port",
			allowed: prodAllowed,
			origin:  "http://10.100.13.17",
			host:    "10.100.13.17:8080",
			want:    true,
		},
		{
			name:    "configured CORS origin",
			allowed: prodAllowed,
			origin:  "https://starbyte.smbu.edu.cn",
			host:    "backend.internal",
			want:    true,
		},
		{
			name:    "empty origin rejected when allowlist configured",
			allowed: prodAllowed,
			origin:  "",
			host:    "10.100.13.17",
			want:    false,
		},
		{
			name:    "empty allowlist still permits origin-less local client",
			allowed: map[string]bool{},
			origin:  "",
			host:    "10.100.13.17",
			want:    true,
		},
		{
			name:    "empty allowlist rejects cross-site origin",
			allowed: map[string]bool{},
			origin:  "https://evil.example",
			host:    "10.100.13.17",
			want:    false,
		},
		{
			name:    "empty allowlist keeps same-host origin",
			allowed: map[string]bool{},
			origin:  "http://10.100.13.17:5173",
			host:    "10.100.13.17:8080",
			want:    true,
		},
		{
			name:    "cross-site origin rejected",
			allowed: prodAllowed,
			origin:  "https://evil.example",
			host:    "10.100.13.17",
			want:    false,
		},
		{
			name:    "malformed origin rejected",
			allowed: prodAllowed,
			origin:  "://not-a-url",
			host:    "10.100.13.17",
			want:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/ws/notifications", nil)
			r.Host = tt.host
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}
			assert.Equal(t, tt.want, checkWSOrigin(r, tt.allowed))
		})
	}
}

func TestWSHandlerCheckOrigin_IPMatchesHost(t *testing.T) {
	h := NewWSHandler(nil, nil, []string{"https://starbyte.smbu.edu.cn"})
	r := httptest.NewRequest(http.MethodGet, "/ws/notifications", nil)
	r.Host = "10.100.13.17"
	r.Header.Set("Origin", "http://10.100.13.17")
	assert.True(t, h.upgrader.CheckOrigin(r))
}
