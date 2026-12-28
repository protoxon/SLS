package filesystem

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"emperror.dev/errors"
	. "github.com/franela/goblin"
)

func TestFilesystem_Path(t *testing.T) {
	g := Goblin(t)
	fs, rfs := NewFs()

	g.Describe("Path", func() {
		g.It("returns the root path for the instance", func() {
			g.Assert(fs.Path()).Equal(filepath.Join(rfs.root, "/server"))
		})
	})
}

// We test against accessing files outside the root directory in the tests, however it
// is still possible for someone to mess up and not properly use this safe path call. In
// order to truly confirm this, we'll try to pass in a symlinked malicious file to all of
// the calls and ensure they all fail with the same reason.
func TestFilesystem_Blocks_Symlinks(t *testing.T) {
	g := Goblin(t)
	fs, rfs := NewFs()

	if err := rfs.CreateServerFileFromString("/../malicious.txt", "external content"); err != nil {
		panic(err)
	}

	if err := os.Mkdir(filepath.Join(rfs.root, "/malicious_dir"), 0o777); err != nil {
		panic(err)
	}

	if err := os.Symlink(filepath.Join(rfs.root, "malicious.txt"), filepath.Join(rfs.root, "/server/symlinked.txt")); err != nil {
		panic(err)
	}

	if err := os.Symlink(filepath.Join(rfs.root, "malicious_does_not_exist.txt"), filepath.Join(rfs.root, "/server/symlinked_does_not_exist.txt")); err != nil {
		panic(err)
	}

	if err := os.Symlink(filepath.Join(rfs.root, "/server/symlinked_does_not_exist.txt"), filepath.Join(rfs.root, "/server/symlinked_does_not_exist2.txt")); err != nil {
		panic(err)
	}

	if err := os.Symlink(filepath.Join(rfs.root, "/malicious_dir"), filepath.Join(rfs.root, "/server/external_dir")); err != nil {
		panic(err)
	}

	g.Describe("Write", func() {
		g.It("cannot write to a file symlinked outside the root", func() {
			payload := []byte("testing")
			err := fs.Write("symlinked.txt", bytes.NewReader(payload), int64(len(payload)), 0o644)
			g.Assert(err).IsNotNil()
			g.Assert(errors.Is(err, ErrBadPathResolution)).IsTrue("err is not ErrBadPathResolution")
		})

		g.It("cannot write to a non-existent file symlinked outside the root", func() {
			payload := []byte("testing what the fuck")
			err := fs.Write("symlinked_does_not_exist.txt", bytes.NewReader(payload), int64(len(payload)), 0o644)
			g.Assert(err).IsNotNil()
			g.Assert(errors.Is(err, ErrBadPathResolution)).IsTrue("err is not ErrBadPathResolution")
		})

		g.It("cannot write to chained symlinks with target that does not exist outside the root", func() {
			payload := []byte("testing what the fuck")
			err := fs.Write("symlinked_does_not_exist2.txt", bytes.NewReader(payload), int64(len(payload)), 0o644)
			g.Assert(err).IsNotNil()
			g.Assert(errors.Is(err, ErrBadPathResolution)).IsTrue("err is not ErrBadPathResolution")
		})

		g.It("cannot write a file to a directory symlinked outside the root", func() {
			payload := []byte("testing")
			err := fs.Write("external_dir/foo.txt", bytes.NewReader(payload), int64(len(payload)), 0o644)
			g.Assert(err).IsNotNil()
			g.Assert(errors.Is(err, ErrBadPathResolution)).IsTrue("err is not ErrNotDirectory")
		})
	})

	g.Describe("CreateDirectory", func() {
		g.It("cannot create a directory outside the root", func() {
			err := fs.CreateDirectory("my_dir", "external_dir")
			g.Assert(err).IsNotNil()
			g.Assert(errors.Is(err, ErrBadPathResolution)).IsTrue("err is not ErrNotDirectory")
		})

		g.It("cannot create a nested directory outside the root", func() {
			err := fs.CreateDirectory("my/nested/dir", "external_dir/foo/bar")
			g.Assert(err).IsNotNil()
			g.Assert(errors.Is(err, ErrBadPathResolution)).IsTrue("err is not ErrNotDirectory")
		})

		g.It("cannot create a nested directory outside the root", func() {
			err := fs.CreateDirectory("my/nested/dir", "external_dir/server")
			g.Assert(err).IsNotNil()
			g.Assert(errors.Is(err, ErrBadPathResolution)).IsTrue("err is not ErrNotDirectory")
		})
	})

	_ = truncateRootDirectory(fs)
}
