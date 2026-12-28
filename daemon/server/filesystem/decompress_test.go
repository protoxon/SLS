package filesystem

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	iofs "io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()

	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDecompressSingleFileReplacesExistingContent(t *testing.T) {
	fs, rfs := NewFs()
	t.Cleanup(func() { _ = os.RemoveAll(rfs.root) })

	if err := rfs.CreateServerFileFromString("in.txt", strings.Repeat("A", 100)); err != nil {
		t.Fatal(err)
	}
	if err := rfs.CreateServerFile("in.txt.gz", gzipBytes(t, []byte("hello"))); err != nil {
		t.Fatal(err)
	}
	if err := fs.DecompressFile(context.Background(), "/", "in.txt.gz"); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(rfs.root, "server", "in.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Fatalf("content = %q", got)
	}
}

func TestDecompressSingleFileUppercaseExtension(t *testing.T) {
	fs, rfs := NewFs()
	t.Cleanup(func() { _ = os.RemoveAll(rfs.root) })

	if err := rfs.CreateServerFile("LOG.GZ", gzipBytes(t, []byte("log-data"))); err != nil {
		t.Fatal(err)
	}
	if err := fs.DecompressFile(context.Background(), "/", "LOG.GZ"); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(rfs.root, "server", "LOG"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "log-data" {
		t.Fatalf("content = %q", got)
	}
	if _, err := os.Stat(filepath.Join(rfs.root, "server", "LOG.GZ")); err != nil {
		t.Fatal("source archive should not be deleted")
	}
}

func TestDecompressSingleFileWithoutExtensionPreservesSource(t *testing.T) {
	fs, rfs := NewFs()
	t.Cleanup(func() { _ = os.RemoveAll(rfs.root) })

	raw := gzipBytes(t, []byte("nbt-payload"))
	if err := rfs.CreateServerFile("level.dat", raw); err != nil {
		t.Fatal(err)
	}
	if err := fs.DecompressFile(context.Background(), "/", "level.dat"); err != nil {
		t.Fatal(err)
	}

	gotSrc, err := os.ReadFile(filepath.Join(rfs.root, "server", "level.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotSrc, raw) {
		t.Fatal("original file must remain intact")
	}
	gotOut, err := os.ReadFile(filepath.Join(rfs.root, "server", "level.dat.decompressed"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotOut) != "nbt-payload" {
		t.Fatalf("decompressed = %q", gotOut)
	}
}

func TestDecompressSingleFileStopsAtDiskLimit(t *testing.T) {
	fs, rfs := NewFs()
	t.Cleanup(func() { _ = os.RemoveAll(rfs.root) })

	const limit = 1 << 20
	fs.SetDiskLimit(limit)
	if err := rfs.CreateServerFile("large.gz", gzipBytes(t, make([]byte, 8<<20))); err != nil {
		t.Fatal(err)
	}

	err := fs.DecompressFile(context.Background(), "/", "large.gz")
	if err == nil {
		t.Fatal("expected disk limit error")
	}
	if !IsErrorCode(err, ErrCodeDiskSpace) {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rfs.root, "server", "large")); !os.IsNotExist(err) {
		t.Fatalf("partial file left behind: %v", err)
	}
	if fs.CachedUsage() > limit {
		t.Fatalf("cached usage %d exceeds limit %d", fs.CachedUsage(), limit)
	}
}

func TestDecompressExtractsEntriesByType(t *testing.T) {
	fs, rfs := NewFs()
	t.Cleanup(func() { _ = os.RemoveAll(rfs.root) })

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "file.txt", Mode: 0o644, Size: 5, Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: "link", Linkname: "file.txt", Mode: 0o777, Typeflag: tar.TypeSymlink}); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: "hard", Linkname: "file.txt", Mode: 0o644, Typeflag: tar.TypeLink}); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: "device", Mode: 0o644, Typeflag: tar.TypeChar, Devmajor: 1, Devminor: 3}); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: "pipe", Mode: 0o644, Typeflag: tar.TypeFifo}); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := rfs.CreateServerFile("bundle.tar.gz", buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := fs.DecompressFile(context.Background(), "/", "bundle.tar.gz"); err != nil {
		t.Fatal(err)
	}

	root := filepath.Join(rfs.root, "server")
	target, err := os.Readlink(filepath.Join(root, "link"))
	if err != nil {
		t.Fatal(err)
	}
	if target != "file.txt" {
		t.Fatalf("symlink target = %q", target)
	}
	for _, name := range []string{"hard", "device", "pipe"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("%s was extracted", name)
		}
	}
}

func TestDecompressZipSymlinkEntry(t *testing.T) {
	fs, rfs := NewFs()
	t.Cleanup(func() { _ = os.RemoveAll(rfs.root) })

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	hdr := &zip.FileHeader{Name: "link"}
	hdr.SetMode(iofs.ModeSymlink | 0o777)
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("target.txt")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := rfs.CreateServerFile("bundle.zip", buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := fs.DecompressFile(context.Background(), "/", "bundle.zip"); err != nil {
		t.Fatal(err)
	}

	target, err := os.Readlink(filepath.Join(rfs.root, "server", "link"))
	if err != nil {
		t.Fatal(err)
	}
	if target != "target.txt" {
		t.Fatalf("symlink target = %q", target)
	}
}

func TestDecompressRejectsLzip(t *testing.T) {
	fs, rfs := NewFs()
	t.Cleanup(func() { _ = os.RemoveAll(rfs.root) })

	if err := rfs.CreateServerFile("archive.lz", []byte("LZIP....")); err != nil {
		t.Fatal(err)
	}
	if err := fs.DecompressFile(context.Background(), "/", "archive.lz"); err == nil {
		t.Fatal("expected lzip archives to be rejected")
	}
}

func TestDecompressRejectsLongEntryNames(t *testing.T) {
	fs, rfs := NewFs()
	t.Cleanup(func() { _ = os.RemoveAll(rfs.root) })

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	name := strings.Repeat("a", maxArchiveEntryNameLength+1)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := rfs.CreateServerFile("long.zip", buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := fs.DecompressFile(context.Background(), "/", "long.zip"); err == nil {
		t.Fatal("expected long archive entry names to be rejected")
	}
}
