package filesystem

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReopenRootAfterDirectoryReplace(t *testing.T) {
	fs, rfs := NewFs()
	t.Cleanup(func() {
		_ = fs.Close()
		_ = os.RemoveAll(rfs.root)
	})

	if err := rfs.CreateServerFileFromString("before.txt", "old"); err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(fs.Path()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(fs.Path(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fs.Path(), "after.txt"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := fs.ReopenRoot(); err != nil {
		t.Fatal(err)
	}
	f, _, err := fs.File("after.txt")
	if err != nil {
		t.Fatalf("expected reopened root to see replacement directory: %v", err)
	}
	_ = f.Close()
	if _, _, err := fs.File("before.txt"); err == nil {
		t.Fatal("expected old file to be gone after directory replacement")
	}
}
