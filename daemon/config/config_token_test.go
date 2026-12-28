package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExpandReadsFileToken(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(secret, []byte("node-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Expand("file://" + secret)
	if err != nil {
		t.Fatal(err)
	}
	if got != "node-token" {
		t.Fatalf("token = %q", got)
	}
}

func TestGetReturnsCopy(t *testing.T) {
	prev := Get()
	t.Cleanup(func() { Set(prev) })
	Set(&Configuration{Debug: false})

	cfg := Get()
	cfg.Debug = true
	if Get().Debug {
		t.Fatal("mutating Get() changed the stored configuration")
	}
}
