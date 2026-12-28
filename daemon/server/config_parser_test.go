package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/protoxon/sls/daemon/config"
	"github.com/protoxon/sls/daemon/server/filesystem"
	"github.com/protoxon/sls/internal/process"
)

func TestFileParserDoesNotCreateMissingFiles(t *testing.T) {
	prev := config.Get()
	cfg := &config.Configuration{
		System: config.SystemConfiguration{DiskCheckInterval: 150},
	}
	cfg.System.User.Uid = os.Getuid()
	cfg.System.User.Gid = os.Getgid()
	config.Set(cfg)
	t.Cleanup(func() { config.Set(prev) })

	root := filepath.Join(t.TempDir(), "server")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	fs, err := filesystem.New(root, nil, 0, nil)
	if err != nil {
		t.Fatal(err)
	}

	var cf process.ConfigurationFile
	if err := json.Unmarshal([]byte(`{"file":"missing.txt","parser":"file","replace":[{"match":"k","replace_with":"v"}]}`), &cf); err != nil {
		t.Fatal(err)
	}

	s, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	s.fs = fs
	s.procConfig = &process.ProcessConfiguration{ConfigurationFiles: []process.ConfigurationFile{cf}}

	s.UpdateConfigurationFiles()

	if _, err := os.Stat(filepath.Join(root, "missing.txt")); !os.IsNotExist(err) {
		t.Fatal("expected missing file parser target to be left uncreated")
	}

	if err := os.WriteFile(filepath.Join(root, "server.properties"), []byte("motd=hi\nport=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var existing process.ConfigurationFile
	if err := json.Unmarshal([]byte(`{"file":"server.properties","parser":"file","replace":[{"match":"port=","replace_with":"port=25565"}]}`), &existing); err != nil {
		t.Fatal(err)
	}
	s.procConfig.ConfigurationFiles = []process.ConfigurationFile{existing}
	s.UpdateConfigurationFiles()

	b, err := os.ReadFile(filepath.Join(root, "server.properties"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "motd=hi\nport=25565\n" {
		t.Fatalf("got %q", b)
	}
}
