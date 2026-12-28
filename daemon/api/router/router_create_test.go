package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/protoxon/sls/daemon/api/auth"
	"github.com/protoxon/sls/daemon/config"
	"github.com/protoxon/sls/daemon/server"
)

func TestPostCreateServerRejectsExistingServer(t *testing.T) {
	config.Set(&config.Configuration{
		RemoteApi: config.RemoteApi{Url: "http://controller"},
	})
	t.Cleanup(func() { config.Set(nil) })
	if err := auth.SetToken("test-token"); err != nil {
		t.Fatal(err)
	}

	instance, err := server.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	instance.SetIDForTest("abc123def456")
	manager := server.NewManager(nil)
	manager.Add(instance)
	engine := New(&Resources{ServerManager: manager, VerifyToken: auth.Verify}).Configure()

	req := httptest.NewRequest(http.MethodPost, "/api/servers", strings.NewReader(`{"id":"abc123def456"}`))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusConflict, rec.Body.String())
	}
	if _, ok := manager.Get("abc123def456"); !ok {
		t.Fatal("expected the existing server to remain loaded")
	}
}
