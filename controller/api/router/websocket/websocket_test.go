package websocket

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/protoxon/sls/controller/config"
)

func TestCheckOrigin(t *testing.T) {
	prev := config.Get()
	config.SetForTest(&config.Configuration{AllowedOrigins: []string{"https://panel.example"}})
	t.Cleanup(func() { config.SetForTest(prev) })

	cases := []struct {
		origin string
		want   bool
	}{
		{"", true},
		{"https://controller.example:5620", true},
		{"https://panel.example", true},
		{"https://evil.example", false},
		{"null", false},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "https://controller.example:5620/api/events/ws", nil)
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		if got := checkOrigin(req); got != tc.want {
			t.Errorf("checkOrigin(%q) = %v, want %v", tc.origin, got, tc.want)
		}
	}

	config.SetForTest(&config.Configuration{AllowedOrigins: []string{"*"}})
	req := httptest.NewRequest(http.MethodGet, "https://controller.example:5620/api/events/ws", nil)
	req.Header.Set("Origin", "https://anywhere.example")
	if !checkOrigin(req) {
		t.Error("wildcard allowed origin rejected a browser origin")
	}
}
