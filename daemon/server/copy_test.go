package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/apex/log"
	"github.com/protoxon/sls/daemon/config"
	"github.com/protoxon/sls/daemon/server/filesystem"
)

func TestCopyPathRejectsEscapingDestination(t *testing.T) {
	prev := config.Get()
	cfg := &config.Configuration{
		System: config.SystemConfiguration{DiskCheckInterval: 150},
	}
	cfg.System.User.Uid = os.Getuid()
	cfg.System.User.Gid = os.Getgid()
	config.Set(cfg)
	t.Cleanup(func() { config.Set(prev) })

	root := t.TempDir()
	serverRoot := filepath.Join(root, "server")
	if err := os.Mkdir(serverRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	fs, err := filesystem.New(serverRoot, nil, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = fs.Close() })

	src := filepath.Join(root, "source.txt")
	if err := os.WriteFile(src, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside.txt")

	logger := log.WithField("test", "copy")
	if err := copyPath(fs, logger, src, "../outside.txt"); err == nil {
		t.Fatal("expected escaping copy destination to fail")
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatal("copy wrote outside the server filesystem")
	}

	if err := copyPath(fs, logger, src, "copied.txt"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(serverRoot, "copied.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "payload" {
		t.Fatalf("copied content %q", got)
	}
}
