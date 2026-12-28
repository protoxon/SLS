package filesystem

import (
	"fmt"
	"io"
	iofs "io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"emperror.dev/errors"
	"github.com/apex/log"
	"github.com/protoxon/sls/daemon/config"
	"github.com/protoxon/sls/daemon/environment"
)

// rootCheckInterval is how often openRoot verifies that the open root directory
// still corresponds to the directory currently at rootPath on disk.
const rootCheckInterval = 50 * time.Millisecond

type Filesystem struct {
	quota   diskQuota
	overlay *OverlayVolume

	root     atomic.Pointer[os.Root]
	rootPath string
	rootMu   sync.Mutex
	replaced []*os.Root
	checked  atomic.Int64

	// mu guards changes to the disk usage that must be checked against the
	// limit, along with the fields tracking reservations below.
	mu sync.RWMutex
	// reserved is the space reserved by writes that have not finished yet.
	reserved int64
	// walking is set while the disk usage is being calculated, during which
	// walkReserved is the space reserved by writes in progress at any point and
	// walkDirty tracks whether any write completed during the walk.
	walking      bool
	walkDirty    bool
	walkReserved int64

	// lookupMu prevents the disk usage from being calculated more than once
	// at the same time.
	lookupMu          sync.Mutex
	lastLookupTime    *usageLookupTime
	lookupInProgress  atomic.Bool
	walkFailed        atomic.Bool
	diskCheckInterval time.Duration

	isTest bool
}

// New creates a new Filesystem instance for a given server.
func New(root string, overlay *OverlayVolume, size int64) (*Filesystem, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}

	fs := &Filesystem{
		overlay:           overlay,
		rootPath:          root,
		diskCheckInterval: time.Duration(config.Get().System.DiskCheckInterval),
		lastLookupTime:    &usageLookupTime{},
	}
	fs.root.Store(r)
	fs.quota.SetLimit(size)
	return fs, nil
}

func (fs *Filesystem) Overlay() *OverlayVolume {
	return fs.overlay
}

// openRoot returns the server's open os.Root, reopening it if the directory at
// rootPath was replaced on disk (e.g., deleted and recreated, or mounted over).
func (fs *Filesystem) openRoot() (*os.Root, error) {
	return fs.openRootChecked(false)
}

func (fs *Filesystem) openRootChecked(force bool) (*os.Root, error) {
	r := fs.root.Load()
	if r == nil {
		return nil, os.ErrClosed
	}
	now := time.Now().UnixNano()
	if !force && now-fs.checked.Load() < int64(rootCheckInterval) {
		return r, nil
	}
	open, err := r.Stat(".")
	if err != nil {
		return nil, err
	}
	current, err := os.Stat(fs.rootPath)
	if err != nil {
		return nil, err
	}
	if os.SameFile(open, current) && !isUnlinked(open) {
		fs.checked.Store(now)
		return r, nil
	}

	fs.rootMu.Lock()
	defer fs.rootMu.Unlock()
	if r2 := fs.root.Load(); r2 != r {
		return r2, nil
	}
	nr, err := os.OpenRoot(fs.rootPath)
	if err != nil {
		return nil, err
	}
	fs.replaced = append(fs.replaced, r)
	fs.root.Store(nr)
	fs.checked.Store(now)
	log.WithField("path", fs.rootPath).Info("server/filesystem: server folder was replaced, opened the new one")
	return nr, nil
}

// ReopenRoot forces the filesystem to reopen its os.Root handle. Overlay
// mount and unmount replace the directory at Path(), so callers must reopen
// immediately rather than waiting for the cached identity check.
func (fs *Filesystem) ReopenRoot() error {
	_, err := fs.openRootChecked(true)
	return err
}

// Close closes the underlying os.Root and any previously replaced root handles.
func (fs *Filesystem) Close() error {
	fs.rootMu.Lock()
	defer fs.rootMu.Unlock()
	for _, r := range fs.replaced {
		_ = r.Close()
	}
	fs.replaced = nil
	r := fs.root.Swap(nil)
	if r != nil {
		return r.Close()
	}
	return nil
}

// cleanRelative normalizes a server-relative path for os.Root. Leading slashes
// are stripped before cleaning so traversal sequences such as "/../foo" or
// "/a/../../b" are rejected rather than silently clamped to the root.
func cleanRelative(p string) (string, error) {
	trimmed := strings.TrimLeft(p, "/")
	if trimmed == "" {
		return ".", nil
	}
	cleaned := path.Clean(trimmed)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || path.IsAbs(cleaned) {
		return "", NewBadPathResolution(p, cleaned)
	}
	return cleaned, nil
}

// Path returns the root path for the Filesystem instance.
func (fs *Filesystem) Path() string {
	return fs.rootPath
}

// rootDirFS adapts an *os.Root to io/fs.FS, io/fs.ReadDirFS, and io/fs.StatFS,
// always opening paths with O_NONBLOCK (and directories with O_DIRECTORY) so a
// named pipe can never block directory listing or tree walks.
type rootDirFS struct {
	root *os.Root
}

func (r rootDirFS) Open(name string) (iofs.File, error) {
	if !iofs.ValidPath(name) {
		return nil, &os.PathError{Op: "open", Path: name, Err: os.ErrInvalid}
	}
	return r.root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}

func (r rootDirFS) Stat(name string) (iofs.FileInfo, error) {
	if !iofs.ValidPath(name) {
		return nil, &os.PathError{Op: "stat", Path: name, Err: os.ErrInvalid}
	}
	return r.root.Stat(name)
}

func (r rootDirFS) ReadDir(name string) ([]iofs.DirEntry, error) {
	if !iofs.ValidPath(name) {
		return nil, &os.PathError{Op: "readdir", Path: name, Err: os.ErrInvalid}
	}
	f, err := r.root.OpenFile(name, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := f.ReadDir(-1)
	slices.SortFunc(entries, func(a, b iofs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, err
}

// Touch acts by creating the given file and path on the disk if it is not present
// already. If it is present, the file is opened using the given flags. The opened
// file is wrapped for disk quota tracking and returned to the caller.
func (fs *Filesystem) Touch(p string, flag int) (File, error) {
	file, currentSize, err := fs.openForWrite(p, flag, 0o644)
	if err != nil {
		return nil, err
	}
	return newQuotaFile(fs, file, currentSize), nil
}

// openForWrite opens p with the given flags, creating it and any missing parent
// directories if it does not exist, and returns it along with the size it had
// when it was opened. The size is read from the opened file rather than from
// the path, since the path can change between being checked and being opened.
// If flag includes O_TRUNC the file is truncated after its size is read.
func (fs *Filesystem) openForWrite(p string, flag int, mode os.FileMode) (*os.File, int64, error) {
	clean, err := cleanRelative(p)
	if err != nil {
		return nil, 0, err
	}
	if clean == "." {
		return nil, 0, &Error{code: ErrCodeIsDirectory, resolved: clean}
	}
	root, err := fs.openRoot()
	if err != nil {
		return nil, 0, err
	}

	if st, err := root.Stat(clean); err == nil {
		if st.IsDir() {
			return nil, 0, &Error{code: ErrCodeIsDirectory, resolved: clean}
		}
		if !st.Mode().IsRegular() {
			return nil, 0, &Error{code: ErrCodeNotRegular, resolved: clean, err: ErrNotRegular}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, 0, mapRootError(p, err)
	} else if dir := path.Dir(clean); dir != "." {
		if err := fs.mkdirAll(dir, 0o755); err != nil {
			return nil, 0, err
		}
	}

	openFlags := (flag &^ os.O_TRUNC) | os.O_CREATE | syscall.O_NONBLOCK
	file, err := openFileRetryBusy(root, clean, openFlags, mode)
	if err != nil {
		return nil, 0, mapRootError(p, err)
	}
	st, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, 0, err
	}
	if st.IsDir() {
		_ = file.Close()
		return nil, 0, &Error{code: ErrCodeIsDirectory, resolved: clean}
	}
	if !st.Mode().IsRegular() {
		_ = file.Close()
		return nil, 0, &Error{code: ErrCodeNotRegular, resolved: clean, err: ErrNotRegular}
	}
	size := st.Size()
	if flag&os.O_TRUNC != 0 {
		if err := file.Truncate(0); err != nil {
			_ = file.Close()
			return nil, 0, err
		}
	}
	return file, size, nil
}

// openFileRetryBusy retries OpenFile up to 3 times on ETXTBSY.
func openFileRetryBusy(root *os.Root, name string, flags int, mode os.FileMode) (*os.File, error) {
	for attempt := uint(0); ; attempt++ {
		f, err := root.OpenFile(name, flags, mode)
		if err != nil && attempt < 3 && errors.Is(err, syscall.ETXTBSY) {
			time.Sleep(100 * time.Millisecond << attempt)
			continue
		}
		return f, err
	}
}

// checkNotDirectory returns an error if p is a directory.
func (fs *Filesystem) checkNotDirectory(p string) error {
	clean, err := cleanRelative(p)
	if err != nil {
		return err
	}
	root, err := fs.openRoot()
	if err != nil {
		return err
	}
	if st, err := root.Lstat(clean); err == nil && st.IsDir() {
		return &Error{code: ErrCodeIsDirectory, resolved: clean}
	}
	return nil
}

func (fs *Filesystem) Write(p string, r io.Reader, newSize int64, mode os.FileMode) error {
	clean, err := cleanRelative(p)
	if err != nil {
		return err
	}
	if err := fs.checkNotDirectory(p); err != nil {
		return err
	}

	if dir := path.Dir(clean); dir != "." {
		if err := fs.mkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	root, err := fs.openRoot()
	if err != nil {
		return err
	}
	_, statErr := root.Lstat(clean)
	existed := statErr == nil

	file, currentSize, err := fs.openForWrite(p, os.O_RDWR, mode)
	if err != nil {
		return err
	}
	closed := false
	defer func() {
		if !closed {
			_ = file.Close()
		}
	}()

	if err := fs.reserveDisk(newSize - currentSize); err != nil {
		if !existed {
			_ = root.Remove(clean)
		}
		return err
	}
	reserved := max(newSize-currentSize, 0)
	var used int64
	defer func() { fs.releaseDisk(reserved, used) }()

	if err := file.Truncate(0); err != nil {
		return err
	}
	used = -currentSize

	var n int64
	if newSize > 0 {
		n, err = io.Copy(file, io.LimitReader(r, newSize))
	}
	closed = true
	if cerr := file.Close(); err == nil {
		err = cerr
	}

	used = n - currentSize

	if err := fs.chownFile(p); err != nil {
		return err
	}
	return err
}

// CreateDirectory creates a new directory (name) at a specified path (p) for
// the server.
func (fs *Filesystem) CreateDirectory(name string, p string) error {
	base := strings.TrimLeft(p, "/")
	child := strings.TrimLeft(name, "/")
	joined := child
	if base != "" {
		if child != "" {
			joined = base + "/" + child
		} else {
			joined = base
		}
	}
	return fs.mkdirAll(joined, 0o755)
}

func (fs *Filesystem) chownFile(name string) error {
	if fs.isTest {
		return nil
	}
	clean, err := cleanRelative(name)
	if err != nil {
		return err
	}
	root, err := fs.openRoot()
	if err != nil {
		return err
	}

	uid := config.Get().System.User.Uid
	gid := config.Get().System.User.Gid
	return mapRootError(name, root.Lchown(clean, uid, gid))
}

// mkdirAll creates the directory p along with any missing parents, chowning
// every directory it creates to the server user so they are not left owned by
// the user the daemon runs as.
func (fs *Filesystem) mkdirAll(p string, mode os.FileMode) error {
	clean, err := cleanRelative(p)
	if err != nil {
		return err
	}
	if clean == "." {
		return nil
	}
	root, err := fs.openRoot()
	if err != nil {
		return err
	}

	var missing []string
	for dir := clean; dir != "." && dir != "/"; dir = path.Dir(dir) {
		if _, err := root.Lstat(dir); err == nil {
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			return mapRootError(p, err)
		}
		missing = append(missing, dir)
	}

	if err := root.MkdirAll(clean, mode); err != nil {
		return mapRootError(p, err)
	}
	for i := len(missing) - 1; i >= 0; i-- {
		if err := fs.chownFile(missing[i]); err != nil {
			return err
		}
	}
	return nil
}

// Chown recursively iterates over a file or directory and sets ownership on all
// underlying files and directories without following symlinks.
func (fs *Filesystem) Chown(p string) error {
	if fs.isTest {
		return nil
	}
	clean, err := cleanRelative(p)
	if err != nil {
		return err
	}
	root, err := fs.openRoot()
	if err != nil {
		return err
	}

	st, err := root.Lstat(clean)
	if err != nil {
		return mapRootError(p, err)
	}

	if err := fs.chownFile(clean); err != nil {
		return fmt.Errorf("server/filesystem: chown: failed to chown path: %w", err)
	}
	if !st.IsDir() {
		return nil
	}

	uid := config.Get().System.User.Uid
	gid := config.Get().System.User.Gid
	if err := iofs.WalkDir(rootDirFS{root}, clean, func(name string, _ iofs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, iofs.ErrNotExist) {
				return nil
			}
			return err
		}
		if name == clean {
			return nil
		}
		if err := root.Lchown(name, uid, gid); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}); err != nil {
		return fmt.Errorf("server/filesystem: chown: failed to chown during walk function: %w", err)
	}
	return nil
}

// ChgrpRecursiveUnsafe sets only the group on each path (recursively), leaving
// owners unchanged. Uses the configured daemon GID.
func ChgrpRecursiveUnsafe(paths ...string) error {
	cfg := config.Get()
	if cfg == nil {
		return nil
	}
	gid := cfg.System.User.Gid

	for _, path := range paths {
		if path == "" {
			continue
		}

		err := filepath.WalkDir(path, func(p string, d iofs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if err := os.Chown(p, -1, gid); err != nil {
				return errors.Wrapf(err, "failed to chgrp %s", p)
			}
			return nil
		})

		if err != nil {
			return errors.Wrapf(err, "failed to recursively chgrp %s", path)
		}
	}
	return nil
}

// ChmodAddGroupRWXRecursiveUnsafe ORs group rwx into the mode of each file and directory.
// This does not verify if the paths are within the servers volume.
func ChmodAddGroupRWXRecursiveUnsafe(paths ...string) error {
	for _, path := range paths {
		if path == "" {
			continue
		}

		err := filepath.WalkDir(path, func(p string, d iofs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			info, err := d.Info()
			if err != nil {
				return err
			}
			mode := info.Mode()
			if err := os.Chmod(p, mode|0o070); err != nil {
				return errors.Wrapf(err, "failed to chmod %s", p)
			}
			return nil
		})

		if err != nil {
			return errors.Wrapf(err, "failed to recursively chmod (group +rwx) %s", path)
		}
	}
	return nil
}

// Destroy closes and deletes the entire filesystem including the server and overlay volume.
// The data directory is not removed if the overlay is still mounted.
func (fs *Filesystem) Destroy() error {
	p := fs.Path()
	var errs []error
	if err := fs.Close(); err != nil {
		errs = append(errs, errors.Wrap(err, "failed to close filesystem"))
	}
	if ov := fs.Overlay(); ov != nil {
		if err := ov.Destroy(); err != nil {
			errs = append(errs, errors.WrapWithDetails(err, "failed to destroy overlay", "path", ov.Root))
			if ov.IsMounted() {
				return errors.Combine(errs...)
			}
		}
	}
	if err := os.RemoveAll(p); err != nil {
		errs = append(errs, errors.WrapWithDetails(err, "failed to remove server files", "path", p))
	}
	if len(errs) > 0 {
		return errors.Combine(errs...)
	}
	return nil
}

// SetBindMountPermissions ensures RW bind mount sources are writable by the daemon user.
// it only sets group to the daemon GID and adds group rwx recursively
func SetBindMountPermissions(mounts []environment.Mount) error {
	for _, m := range mounts {
		if m.Default {
			continue
		}
		if m.ReadOnly {
			continue
		}
		if m.Source == "" {
			continue
		}

		if _, err := os.Stat(m.Source); err != nil {
			if os.IsNotExist(err) {
				log.WithField("mount_source", m.Source).WithField("mount_target", m.Target).Error("bind mount source does not exist")
				continue
			} else {
				return errors.Wrapf(err, "failed to stat bind mount source %s", m.Source)
			}
		}

		if err := ChgrpRecursiveUnsafe(m.Source); err != nil {
			return errors.Wrapf(err, "failed to set bind mount group %s", m.Source)
		}
		if err := ChmodAddGroupRWXRecursiveUnsafe(m.Source); err != nil {
			return errors.Wrapf(err, "failed to set bind mount mode %s", m.Source)
		}
	}

	return nil
}
