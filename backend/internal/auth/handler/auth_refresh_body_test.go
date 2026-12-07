package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Yogdunana/StarByte/backend/internal/auth/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type authTokenBody struct {
	Data struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	} `json:"data"`
}

func loginResponse(t *testing.T, headers map[string]string) (*httptest.ResponseRecorder, *cookieStubService) {
	t.Helper()
	stub := &cookieStubService{loginResp: &dto.LoginResponse{
		AccessToken:      "at-login",
		RefreshToken:     "rt-login",
		RefreshExpiresIn: 604800,
	}}
	h := NewAuthHandler(stub)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("request_id", "rid")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"username":"alice","password":"Passw0rd1"}`))
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	c.Request = req

	h.Login(c)
	return w, stub
}

func refreshResponse(t *testing.T, headers map[string]string) (*httptest.ResponseRecorder, *cookieStubService) {
	t.Helper()
	stub := &cookieStubService{refreshResp: &dto.RefreshResponse{
		AccessToken:      "at-refreshed",
		RefreshToken:     "rt-rotated",
		RefreshExpiresIn: 604800,
	}}
	h := NewAuthHandler(stub)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("request_id", "rid")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(""))
	req.AddCookie(&http.Cookie{Name: refreshCookieName, Value: "rt-cookie"})
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	c.Request = req

	h.RefreshToken(c)
	return w, stub
}

func decodeTokenBody(t *testing.T, w *httptest.ResponseRecorder) authTokenBody {
	t.Helper()
	var body authTokenBody
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	return body
}

// TestLogin_BrowserBodyOmitsRefreshToken 证明浏览器登录只通过 HttpOnly Cookie 下发 refresh token。
func TestLogin_BrowserBodyOmitsRefreshToken(t *testing.T) {
	for _, headers := range []map[string]string{
		{"Origin": "https://starbyte.example"},
		{"Referer": "https://starbyte.example/login"},
		{"X-Client-Type": "web"},
	} {
		w, _ := loginResponse(t, headers)
		require.Equal(t, http.StatusOK, w.Code)
		assert.Empty(t, decodeTokenBody(t, w).Data.RefreshToken, headers)
		ck := findCookie(w, refreshCookieName)
		require.NotNil(t, ck)
		assert.Equal(t, "rt-login", ck.Value, "Cookie 仍须携带 refresh token")
	}
}

// TestLogin_MobileBodyKeepsRefreshToken 证明无浏览器特征时保留 body 返回，兼容移动端。
func TestLogin_MobileBodyKeepsRefreshToken(t *testing.T) {
	w, _ := loginResponse(t, nil)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "rt-login", decodeTokenBody(t, w).Data.RefreshToken)
}

// TestRefreshToken_BrowserBodyOmitsRefreshToken 证明刷新接口对浏览器同样不回传 refresh token。
func TestRefreshToken_BrowserBodyOmitsRefreshToken(t *testing.T) {
	w, stub := refreshResponse(t, map[string]string{"Origin": "https://starbyte.example"})
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "rt-cookie", stub.refreshGot)
	assert.Empty(t, decodeTokenBody(t, w).Data.RefreshToken)
	ck := findCookie(w, refreshCookieName)
	require.NotNil(t, ck)
	assert.Equal(t, "rt-rotated", ck.Value)
}

// TestRefreshToken_MobileBodyKeepsRefreshToken 证明移动端刷新仍可从 body 取新 token。
func TestRefreshToken_MobileBodyKeepsRefreshToken(t *testing.T) {
	w, _ := refreshResponse(t, nil)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "rt-rotated", decodeTokenBody(t, w).Data.RefreshToken)
}
