package filesystem

import (
	"bytes"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	. "github.com/franela/goblin"

	"github.com/protoxon/sls/daemon/config"
)

func NewFs() (*Filesystem, *rootFs) {
	cfg := &config.Configuration{
		System: config.SystemConfiguration{
			RootDirectory:     "/server",
			DiskCheckInterval: 150,
		},
		RemoteApi: config.RemoteApi{
			Url:   "",
			Token: "abc",
		},
	}
	cfg.System.User.Uid = os.Getuid()
	cfg.System.User.Gid = os.Getgid()
	config.Set(cfg)

	tmpDir, err := os.MkdirTemp(os.TempDir(), "sls")
	if err != nil {
		panic(err)
	}

	rfs := rootFs{root: tmpDir}

	p := filepath.Join(tmpDir, "server")
	if err := os.Mkdir(p, 0o755); err != nil {
		panic(err)
	}

	fs, _ := New(p, nil, 0)
	fs.isTest = true
	if err := truncateRootDirectory(fs); err != nil {
		panic(err)
	}

	return fs, &rfs
}

type rootFs struct {
	root string
}

// truncateRootDirectory removes all files and directories from the filesystem
// and resets its disk usage and limit.
func truncateRootDirectory(fs *Filesystem) error {
	root, err := fs.openRoot()
	if err != nil {
		return err
	}
	entries, err := rootDirFS{root}.ReadDir(".")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := root.RemoveAll(e.Name()); err != nil {
			return err
		}
	}

	fs.mu.Lock()
	defer fs.mu.Unlock()
	// Space reserved by writes that are still in progress remains in use.
	fs.quota.SetUsage(fs.reserved)
	fs.quota.SetLimit(0)
	return nil
}

func (rfs *rootFs) CreateServerFile(p string, c []byte) error {
	f, err := os.Create(filepath.Join(rfs.root, "server", p))

	if err == nil {
		_, _ = f.Write(c)
		_ = f.Close()
	}

	return err
}

func (rfs *rootFs) CreateServerFileFromString(p string, c string) error {
	return rfs.CreateServerFile(p, []byte(c))
}

func (rfs *rootFs) StatServerFile(p string) (os.FileInfo, error) {
	return os.Stat(filepath.Join(rfs.root, "server", p))
}

func TestFilesystem_Write(t *testing.T) {
	g := Goblin(t)
	fs, _ := NewFs()

	g.Describe("Open and WriteFile", func() {
		buf := &bytes.Buffer{}

		// Test that a file can be written to the disk and that the disk space used as a result
		// is updated correctly in the end.
		g.It("can create a new file", func() {
			r := bytes.NewReader([]byte("test file content"))

			g.Assert(fs.CachedUsage()).Equal(int64(0))

			err := fs.Write("test.txt", r, r.Size(), 0o644)
			g.Assert(err).IsNil()

			content, err := os.ReadFile(filepath.Join(fs.Path(), "test.txt"))
			g.Assert(err).IsNil()
			g.Assert(string(content)).Equal("test file content")
			g.Assert(fs.CachedUsage()).Equal(r.Size())
		})

		g.It("can create a new file inside a nested directory with leading slash", func() {
			r := bytes.NewReader([]byte("test file content"))

			err := fs.Write("/some/nested/test.txt", r, r.Size(), 0o644)
			g.Assert(err).IsNil()

			content, err := os.ReadFile(filepath.Join(fs.Path(), "some/nested/test.txt"))
			g.Assert(err).IsNil()
			g.Assert(string(content)).Equal("test file content")
		})

		g.It("can create a new file inside a nested directory without a trailing slash", func() {
			r := bytes.NewReader([]byte("test file content"))

			err := fs.Write("some/../foo/bar/test.txt", r, r.Size(), 0o644)
			g.Assert(err).IsNil()

			content, err := os.ReadFile(filepath.Join(fs.Path(), "foo/bar/test.txt"))
			g.Assert(err).IsNil()
			g.Assert(string(content)).Equal("test file content")
		})

		g.It("cannot create a file outside the root directory", func() {
			r := bytes.NewReader([]byte("test file content"))

			err := fs.Write("/some/../foo/../../test.txt", r, r.Size(), 0o644)
			g.Assert(err).IsNotNil()
			g.Assert(errors.Is(err, ErrBadPathResolution)).IsTrue("err is not ErrBadPathResolution")
		})

		g.It("cannot write a file that exceeds the disk limits", func() {
			fs.SetDiskLimit(1024)

			b := make([]byte, 1025)
			_, err := rand.Read(b)
			g.Assert(err).IsNil()
			g.Assert(len(b)).Equal(1025)

			r := bytes.NewReader(b)
			err = fs.Write("test.txt", r, int64(len(b)), 0o644)
			g.Assert(err).IsNotNil()
			g.Assert(IsErrorCode(err, ErrCodeDiskSpace)).IsTrue()
		})

		g.It("truncates the file when writing new contents", func() {
			r := bytes.NewReader([]byte("original data"))
			err := fs.Write("test.txt", r, r.Size(), 0o644)
			g.Assert(err).IsNil()

			r = bytes.NewReader([]byte("new data"))
			err = fs.Write("test.txt", r, r.Size(), 0o644)
			g.Assert(err).IsNil()

			content, err := os.ReadFile(filepath.Join(fs.Path(), "test.txt"))
			g.Assert(err).IsNil()
			g.Assert(string(content)).Equal("new data")
		})

		g.AfterEach(func() {
			buf.Truncate(0)
			_ = truncateRootDirectory(fs)
		})
	})
}

func TestFilesystem_CreateDirectory(t *testing.T) {
	g := Goblin(t)
	fs, rfs := NewFs()

	g.Describe("CreateDirectory", func() {
		g.It("should create missing directories automatically", func() {
			err := fs.CreateDirectory("test", "foo/bar/baz")
			g.Assert(err).IsNil()

			st, err := rfs.StatServerFile("foo/bar/baz/test")
			g.Assert(err).IsNil()
			g.Assert(st.IsDir()).IsTrue()
			g.Assert(st.Name()).Equal("test")
		})

		g.It("should work with leading and trailing slashes", func() {
			err := fs.CreateDirectory("test", "/foozie/barzie/bazzy/")
			g.Assert(err).IsNil()

			st, err := rfs.StatServerFile("foozie/barzie/bazzy/test")
			g.Assert(err).IsNil()
			g.Assert(st.IsDir()).IsTrue()
			g.Assert(st.Name()).Equal("test")
		})

		g.It("should not allow the creation of directories outside the root", func() {
			err := fs.CreateDirectory("test", "e/../../something")
			g.Assert(err).IsNotNil()
			g.Assert(errors.Is(err, ErrBadPathResolution)).IsTrue("err is not ErrBadPathResolution")
		})

		g.It("should not increment the disk usage", func() {
			err := fs.CreateDirectory("test", "/")
			g.Assert(err).IsNil()
			g.Assert(fs.CachedUsage()).Equal(int64(0))
		})

		g.AfterEach(func() {
			_ = truncateRootDirectory(fs)
		})
	})
}
