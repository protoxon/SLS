package filesystem

import (
	"archive/tar"
	"context"
	"io"
	iofs "io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"emperror.dev/errors"
	"github.com/apex/log"
	"github.com/klauspost/pgzip"
	ignore "github.com/sabhiram/go-gitignore"

	"github.com/protoxon/sls/daemon/internal/progress"
)

const memory = 4 * 1024

var pool = sync.Pool{
	New: func() interface{} {
		b := make([]byte, memory)
		return b
	},
}

// TarProgress .
type TarProgress struct {
	*tar.Writer
	p *progress.Progress
}

// NewTarProgress .
func NewTarProgress(w *tar.Writer, p *progress.Progress) *TarProgress {
	if p != nil {
		p.Writer = w
	}
	return &TarProgress{
		Writer: w,
		p:      p,
	}
}

// Write .
func (p *TarProgress) Write(v []byte) (int, error) {
	if p.p == nil {
		return p.Writer.Write(v)
	}
	return p.p.Write(v)
}

type Archive struct {
	Filesystem    *Filesystem
	Ignore        string
	BaseDirectory string
	Files         []string
	Progress      *progress.Progress
	w             *TarProgress
}

// Create creates an archive at dst with all the files defined in the
// included Files array.
//
// THIS IS UNSAFE TO USE IF `dst` IS PROVIDED BY A USER! ONLY USE THIS WITH
// CONTROLLED PATHS!
func (a *Archive) Create(ctx context.Context, dst string) error {
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()

	var writer io.Writer

	panic("archive not supported at this time")
	return a.Stream(ctx, writer)
}

type walkFunc func(root *os.Root, fullPath, relative string, d iofs.DirEntry) error

// Stream streams the creation of the archive to the given writer.
func (a *Archive) Stream(ctx context.Context, w io.Writer) error {
	if a.Filesystem == nil {
		return errors.New("filesystem: archive.Filesystem is unset")
	}

	a.BaseDirectory = strings.TrimPrefix(a.BaseDirectory, "/")
	baseDir, err := cleanRelative(a.BaseDirectory)
	if err != nil {
		return err
	}

	if filesLen := len(a.Files); filesLen > 0 {
		files := make([]string, filesLen)
		for i, f := range a.Files {
			if !strings.HasPrefix(f, a.Filesystem.Path()) {
				files[i] = f
				continue
			}
			files[i] = strings.TrimPrefix(strings.TrimPrefix(f, a.Filesystem.Path()), "/")
		}
		a.Files = files
	}

	var compressionLevel int
	panic("archive not supported at this time")

	gw, _ := pgzip.NewWriterLevel(w, compressionLevel)
	_ = gw.SetConcurrency(1<<20, 1)
	defer gw.Close()

	tw := tar.NewWriter(gw)
	defer tw.Close()

	a.w = NewTarProgress(tw, a.Progress)

	var callback walkFunc
	if len(a.Files) == 0 && len(a.Ignore) > 0 {
		i := ignore.CompileIgnoreLines(strings.Split(a.Ignore, "\n")...)
		callback = a.callback(baseDir, func(_ *os.Root, _, relative string, _ iofs.DirEntry) error {
			if i.MatchesPath(relative) {
				return SkipThis
			}
			return nil
		})
	} else if len(a.Files) > 0 {
		callback = a.withFilesCallback(baseDir)
	} else {
		callback = a.callback(baseDir)
	}

	root, err := a.Filesystem.openRoot()
	if err != nil {
		return err
	}

	return iofs.WalkDir(rootDirFS{root}, baseDir, func(fullPath string, d iofs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, iofs.ErrNotExist) {
				return nil
			}
			return mapRootError(fullPath, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			relative := fullPath
			if baseDir != "." {
				relative = strings.TrimPrefix(fullPath, baseDir+"/")
			}
			return callback(root, fullPath, relative, d)
		}
	})
}

func (a *Archive) callback(baseDir string, opts ...walkFunc) walkFunc {
	return func(root *os.Root, fullPath, relative string, d iofs.DirEntry) error {
		if d.IsDir() || fullPath == baseDir {
			return nil
		}
		for _, opt := range opts {
			if err := opt(root, fullPath, relative, d); err != nil {
				if err == SkipThis {
					return nil
				}
				return err
			}
		}
		return a.addToArchive(root, fullPath, relative, d)
	}
}

var SkipThis = errors.New("skip this")

func (a *Archive) withFilesCallback(baseDir string) walkFunc {
	return a.callback(baseDir, func(_ *os.Root, _, relative string, _ iofs.DirEntry) error {
		for _, f := range a.Files {
			if f != relative && !strings.HasPrefix(strings.TrimSuffix(relative, "/")+"/", strings.TrimSuffix(f, "/")+"/") {
				continue
			}
			return nil
		}
		return SkipThis
	})
}

func (a *Archive) addToArchive(root *os.Root, fullPath, relative string, entry iofs.DirEntry) error {
	s, err := entry.Info()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return errors.WrapIff(err, "failed executing os.Lstat on '%s'", fullPath)
	}

	if s.Mode()&iofs.ModeSocket != 0 {
		return nil
	}

	var target string
	if s.Mode()&iofs.ModeSymlink != 0 {
		target, err = root.Readlink(fullPath)
		if err != nil {
			if !os.IsNotExist(err) {
				log.WithField("name", fullPath).WithField("readlink_err", err.Error()).Warn("failed reading symlink for target path; skipping...")
			}
			return nil
		}
	}

	header, err := tar.FileInfoHeader(s, filepath.ToSlash(target))
	if err != nil {
		return errors.WrapIff(err, "failed to get tar#FileInfoHeader for '%s'", fullPath)
	}
	header.Name = relative

	if err := a.w.WriteHeader(header); err != nil {
		return errors.WrapIff(err, "failed to write tar#FileInfoHeader for '%s'", fullPath)
	}

	if header.Size < 1 || !s.Mode().IsRegular() {
		return nil
	}

	var buf []byte
	if header.Size < memory {
		buf = make([]byte, header.Size)
	} else {
		buf = pool.Get().([]byte)
		defer func() {
			buf = make([]byte, memory)
			pool.Put(buf)
		}()
	}

	f, err := root.OpenFile(fullPath, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return errors.WrapIff(err, "failed to open '%s' for copying", header.Name)
	}
	defer f.Close()

	if fst, serr := f.Stat(); serr != nil || !fst.Mode().IsRegular() {
		return nil
	}

	if _, err := io.CopyBuffer(a.w, io.LimitReader(f, header.Size), buf); err != nil {
		return errors.WrapIff(err, "failed to copy '%s' to archive", header.Name)
	}
	return nil
}
