package server

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/protoxon/sls/daemon/config"
	"github.com/protoxon/sls/daemon/models"
	"github.com/protoxon/sls/internal/api"
	"github.com/protoxon/sls/internal/process"
)

func TestConfigReturnsIndependentSnapshot(t *testing.T) {
	s, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	s.cfg.Invocation = "original"
	s.cfg.Build.MemoryLimit = 1024

	cfg := s.Config()
	cfg.Invocation = "mutated"
	cfg.Build.MemoryLimit = 1

	got := s.Config()
	if got.Invocation != "original" {
		t.Fatalf("snapshot mutation changed live invocation: %q", got.Invocation)
	}
	if got.Build.MemoryLimit != 1024 {
		t.Fatalf("snapshot mutation changed live memory limit: %d", got.Build.MemoryLimit)
	}
}

func TestConfigConcurrentReadWrite(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "servers", "paper", "1"), 0o755); err != nil {
		t.Fatal(err)
	}
	prev := config.Get()
	cfg := &config.Configuration{
		System: config.SystemConfiguration{
			RootDirectory: root,
			Servers:       filepath.Join(root, "servers"),
		},
	}
	config.Set(cfg)
	t.Cleanup(func() { config.Set(prev) })

	s, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	s.SetIDForTest("okserver0001")

	const n = 50
	var wg sync.WaitGroup
	wg.Add(n * 2)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			syncCfg := models.ServerConfiguration{
				Id:                   "okserver0001",
				Invocation:           "run",
				Image:                "img",
				SoftwareVersion:      "1.0",
				ServerFolder:         "paper/1",
				Limits:               api.Limits{MemoryLimit: int64(i + 1)},
				ProcessConfiguration: &process.ProcessConfiguration{},
			}
			if err := s.SyncWithConfiguration(syncCfg); err != nil {
				t.Errorf("sync: %v", err)
			}
			s.cfg.SetSuspended(i%2 == 0)
		}(i)
		go func() {
			defer wg.Done()
			_ = s.Config()
			_ = s.IsSuspended()
			_ = s.DiskSpace()
			_ = s.MemoryLimit()
		}()
	}
	wg.Wait()
}
