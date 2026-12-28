package server

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"emperror.dev/errors"
	"github.com/protoxon/sls/daemon/models"
	"github.com/protoxon/sls/internal/process"
)

func TestInitServerRejectsInvalidId(t *testing.T) {
	m, root := unloadedTestManager(t)
	for _, sid := range []string{"", "..", "../other", "/srv", "short", "okserver0001/../../other", "IIIIIIIIIIII"} {
		t.Run(sid, func(t *testing.T) {
			cfg := models.ServerConfiguration{
				Id:                   sid,
				Persists:             true,
				Image:                "img",
				ServerFolder:         "paper/1",
				ProcessConfiguration: &process.ProcessConfiguration{},
			}
			if s, err := m.InitServer(context.Background(), cfg); err == nil {
				t.Fatalf("expected an error for id %q, server root is %s", sid, s.Filesystem().Path())
			} else if !errors.Is(err, ErrInvalidServerConfig) {
				t.Fatalf("expected ErrInvalidServerConfig for id %q, got %v", sid, err)
			}
		})
	}
	for _, p := range []string{"other", "data"} {
		if p == "data" {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, p)); !os.IsNotExist(err) {
			t.Errorf("expected %s to not be created outside of the data directory", p)
		}
	}
}

func TestSyncWithConfigurationRejectsIdChange(t *testing.T) {
	s, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	s.SetIDForTest("okserver0001")
	err = s.SyncWithConfiguration(models.ServerConfiguration{
		Id:                   "zzzzzzzzzzzz",
		ProcessConfiguration: &process.ProcessConfiguration{},
	})
	if err == nil {
		t.Fatal("expected an error when the configuration is for a different server")
	}
}

func TestSyncWithConfigurationRejectsInvalidId(t *testing.T) {
	s, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	err = s.SyncWithConfiguration(models.ServerConfiguration{
		Id:                   "../other",
		ProcessConfiguration: &process.ProcessConfiguration{},
	})
	if err == nil {
		t.Fatal("expected an error for an invalid server id")
	}
	if !errors.Is(err, ErrInvalidServerConfig) {
		t.Fatalf("expected ErrInvalidServerConfig, got %v", err)
	}
}
