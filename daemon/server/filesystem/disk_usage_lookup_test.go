package filesystem

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func randomBytes(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}

// A walk that fails part of the way through has only counted some of the files,
// so it must not lower the cached usage.
func TestFailedDiskUsageWalkDoesNotLowerUsage(t *testing.T) {
	fs, rfs := NewFs()
	t.Cleanup(func() { _ = os.RemoveAll(rfs.root) })

	fs.quota.SetUsage(12345)
	if err := os.RemoveAll(filepath.Join(rfs.root, "server")); err != nil {
		t.Fatal(err)
	}

	_, err := fs.DiskUsage(false)
	if err == nil {
		t.Fatal("expected disk usage walk to fail")
	}
	if fs.CachedUsage() != 12345 {
		t.Fatalf("cached usage = %d, want 12345", fs.CachedUsage())
	}
}

// A caller that found the cache stale and waited for another walk to finish
// uses that walk's result instead of walking the disk again.
func TestQueuedDiskUsageLookupUsesRefreshedCache(t *testing.T) {
	fs, rfs := NewFs()
	t.Cleanup(func() { _ = os.RemoveAll(rfs.root) })

	if err := rfs.CreateServerFile("a", randomBytes(t, 4096)); err != nil {
		t.Fatal(err)
	}

	fs.lookupMu.Lock()
	done := make(chan error, 1)
	go func() {
		_, err := fs.DiskUsage(false)
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)

	fs.lastLookupTime.Set(time.Now())
	fs.quota.SetUsage(12345)
	fs.lookupMu.Unlock()

	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if fs.CachedUsage() != 12345 {
		t.Fatalf("cached usage = %d, want 12345", fs.CachedUsage())
	}
}

func TestDirectorySizeCountsAllocatedBlocks(t *testing.T) {
	fs, rfs := NewFs()
	t.Cleanup(func() { _ = os.RemoveAll(rfs.root) })

	p := filepath.Join(rfs.root, "server", "prealloc.bin")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	const allocSize = 1 << 20
	if err := unix.Fallocate(int(f.Fd()), unix.FALLOC_FL_KEEP_SIZE, 0, allocSize); err != nil {
		if err == unix.EOPNOTSUPP || err == unix.ENOSYS {
			t.Skipf("fallocate KEEP_SIZE unsupported on test filesystem: %v", err)
		}
		t.Fatal(err)
	}

	size, err := fs.DirectorySize("/")
	if err != nil {
		t.Fatal(err)
	}
	if size < allocSize {
		t.Fatalf("directory size = %d, want at least %d", size, allocSize)
	}
}

func TestHasSpaceAvailableFailsClosedAfterWalkError(t *testing.T) {
	fs, rfs := NewFs()
	t.Cleanup(func() { _ = os.RemoveAll(rfs.root) })

	fs.SetDiskLimit(10 << 20)
	if err := os.RemoveAll(filepath.Join(rfs.root, "server")); err != nil {
		t.Fatal(err)
	}

	if fs.HasSpaceAvailable(false) {
		t.Fatal("expected HasSpaceAvailable(false) to fail closed")
	}
	if fs.HasSpaceAvailable(true) {
		t.Fatal("expected HasSpaceAvailable(true) to fail closed")
	}
}
