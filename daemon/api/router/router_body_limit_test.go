package router

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/protoxon/sls/daemon/api/auth"
	"github.com/protoxon/sls/daemon/config"
	"github.com/protoxon/sls/internal/httperror"
)

func TestLimitJSONBodyCapsJSONRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(limitJSONBody(64))

	r.POST("/api/servers/:server/power", func(c *gin.Context) {
		_, err := io.ReadAll(c.Request.Body)
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.Status(http.StatusOK)
	})

	oversized := strings.Repeat("x", 256)
	req := httptest.NewRequest(http.MethodPost, "/api/servers/test-id/power", strings.NewReader(oversized))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/servers/test-id/power", strings.NewReader(`{"action":"start"}`))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("small body status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestDaemonRouteErrors(t *testing.T) {
	prev := config.Get()
	config.Set(&config.Configuration{RemoteApi: config.RemoteApi{Url: "http://controller"}})
	t.Cleanup(func() { config.Set(prev) })
	if err := auth.SetToken("test-token"); err != nil {
		t.Fatal(err)
	}
	engine := New(&Resources{VerifyToken: auth.Verify}).Configure()

	cases := []struct {
		method, path string
		status       int
		detail       string
	}{
		{http.MethodGet, "/api/missing", http.StatusNotFound, "no matching route"},
		{http.MethodGet, "/api/servers", http.StatusMethodNotAllowed, "method not allowed for route"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Authorization", "Bearer test-token")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		var body httperror.Error
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != tc.status || body.Detail != tc.detail {
			t.Fatalf("%s %s = %d: %s", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
}
