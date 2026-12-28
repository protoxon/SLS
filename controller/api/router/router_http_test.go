package router

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/protoxon/sls/controller/api/router/middleware"
	"github.com/protoxon/sls/controller/config"
	"github.com/protoxon/sls/internal/httperror"
)

func TestControllerLimitsJSONBody(t *testing.T) {
	rt, _ := testTokenRouter(t)
	body := `{"name":"` + strings.Repeat("a", int(maxJSONRequestBodySize)) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/tokens", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(middleware.WithLocalAdmin(req.Context()))
	w := httptest.NewRecorder()
	rt.Handler.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "request body too large") {
		t.Fatalf("oversized body = %d: %s", w.Code, w.Body.String())
	}
}

func TestLimitJSONBodySkipsRegistry(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(limitJSONBody(8))
	read := func(c *gin.Context) {
		if _, err := io.ReadAll(c.Request.Body); err != nil {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.Status(http.StatusOK)
	}
	r.POST("/api/servers", read)
	r.POST("/v2/repo/blobs/uploads/", read)

	for path, want := range map[string]int{
		"/api/servers":            http.StatusRequestEntityTooLarge,
		"/v2/repo/blobs/uploads/": http.StatusOK,
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, strings.NewReader(strings.Repeat("x", 64))))
		if w.Code != want {
			t.Fatalf("POST %s = %d, want %d", path, w.Code, want)
		}
	}
}

func TestControllerRouteErrors(t *testing.T) {
	rt, _ := testTokenRouter(t)
	cases := []struct {
		method, path string
		status       int
		detail       string
	}{
		{http.MethodGet, "/api/missing", http.StatusNotFound, "no matching route"},
		{http.MethodPut, "/api/auth", http.StatusMethodNotAllowed, "method not allowed for route"},
	}
	for _, tc := range cases {
		w := doJSON(t, rt.Handler, tc.method, tc.path, "", nil, true)
		var body httperror.Error
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != tc.status || body.Detail != tc.detail {
			t.Fatalf("%s %s = %d: %s", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
}

func TestControllerTrustedProxies(t *testing.T) {
	rt, _ := testTokenRouter(t)
	clientIP := func() string {
		engine := rt.Configure()
		engine.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })
		req := httptest.NewRequest(http.MethodGet, "/ip", nil)
		req.RemoteAddr = "10.0.0.1:1234"
		req.Header.Set("X-Forwarded-For", "203.0.113.9")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		return w.Body.String()
	}
	if got := clientIP(); got != "10.0.0.1" {
		t.Fatalf("untrusted proxy client IP = %q, want 10.0.0.1", got)
	}
	config.Update(func(c *config.Configuration) { c.Api.TrustedProxies = []string{"10.0.0.1"} })
	if got := clientIP(); got != "203.0.113.9" {
		t.Fatalf("trusted proxy client IP = %q, want 203.0.113.9", got)
	}
}
