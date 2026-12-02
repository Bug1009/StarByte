package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Yogdunana/StarByte/backend/internal/announcement/service"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware/auth"
)

func TestPin_InvalidJSONReturnsBadRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := New(service.New(nil, nil))
	r := gin.New()
	r.POST("/announcements/:id/pin", func(c *gin.Context) {
		c.Set(auth.ContextKeyUserID, uuid.NewString())
		c.Set("user_permissions", []string{"*"})
		h.Pin(c)
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/announcements/"+uuid.NewString()+"/pin", strings.NewReader(`{"pinned": tru`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid json should be 400, got %d body=%s", w.Code, w.Body.String())
	}
}
