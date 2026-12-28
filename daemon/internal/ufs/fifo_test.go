//go:build unix

package ufs_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/protoxon/sls/daemon/internal/ufs"
)

// Opening a named pipe returns an error rather than blocking.
func TestOpenNamedPipeDoesNotBlock(t *testing.T) {
	fs, err := newTestUnixFS()
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Cleanup()

	if err := unix.Mkfifo(filepath.Join(fs.Root, "pipe"), 0o644); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		f, err := fs.Open("pipe")
		if err == nil {
			_ = f.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected an error for a named pipe")
		}
		if !errors.Is(err, ufs.ErrNotRegular) {
			t.Fatalf("expected ErrNotRegular, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked on a named pipe")
	}
}
