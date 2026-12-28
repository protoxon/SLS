package server

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"emperror.dev/errors"
	"github.com/apex/log"
	"github.com/protoxon/sls/daemon/config"
	"github.com/protoxon/sls/daemon/server/filesystem"
)

// PerformCopy runs the copy entries from the server config. Each entry has Source
// and Target: Source is resolved relative to the SLS root or must be under
// root/allowed mounts; Target is relative to the server filesystem. Called after
// the overlay is mounted so files land in the visible merged fs.
func (s *Server) PerformCopy() error {
	copyList := s.cfg.snapshot().Copy
	if len(copyList) == 0 {
		return nil
	}

	cfg := config.Get()
	rootDir := cfg.System.RootDirectory
	resolvedRoot, err := resolveMountPath(rootDir, cfg.System.User.Uid)
	if err != nil {
		s.Log().WithError(err).WithField("root", rootDir).Warn("copy: failed to resolve SLS root")
		return nil
	}

	var allowed []string
	for _, a := range cfg.System.AllowedMounts {
		resolved, err := resolveMountPath(a, cfg.System.User.Uid)
		if err != nil {
			s.Log().WithField("allowed_mount", a).WithField("error", err).Warn("copy: ignoring allowed mount point")
			continue
		}
		if resolved == "/" && filepath.Clean(a) != "/" {
			s.Log().WithField("allowed_mount", a).Warn("copy: ignoring allowed mount point, it resolves to the root directory")
			continue
		}
		allowed = append(allowed, resolved)
	}

	for _, entry := range copyList {
		sourceSpec := strings.TrimSpace(entry.Source)
		targetSpec := strings.TrimSpace(entry.Target)
		if sourceSpec == "" || targetSpec == "" {
			s.Log().WithField("source", entry.Source).WithField("target", entry.Target).Warn("invalid copy entry: empty source or target")
			continue
		}

		var absSource string
		if filepath.IsAbs(sourceSpec) {
			absSource, err = filepath.Abs(filepath.Clean(sourceSpec))
			if err != nil {
				s.Log().WithError(err).WithField("source", sourceSpec).Warn("copy: failed to resolve source")
				continue
			}
		} else {
			absSource = filepath.Join(rootDir, filepath.Clean(sourceSpec))
		}

		resolved, err := resolveMountPath(absSource, cfg.System.User.Uid)
		if err != nil {
			s.Log().WithError(err).WithField("source", absSource).Warn("copy: failed to resolve source")
			continue
		}
		if !isCopySourceAllowed(resolved, resolvedRoot, allowed) {
			s.Log().WithField("source", resolved).Warn("copy: source path not under SLS root or allowed_mounts, skipping")
			continue
		}

		targetClean := filepath.ToSlash(filepath.Clean(targetSpec))
		if targetClean == ".." || strings.HasPrefix(targetClean, "../") {
			s.Log().WithField("target", targetSpec).Warn("copy: target escapes server filesystem, skipping")
			continue
		}

		if err := copyPath(s.Filesystem(), s.Log(), resolved, targetClean); err != nil {
			s.Log().WithError(err).WithField("source", resolved).WithField("target", targetClean).Warn("copy: failed to copy")
			continue
		}

		if err := s.Filesystem().Chown(targetClean); err != nil {
			s.Log().WithError(err).WithField("path", targetClean).Warn("copy: failed to chown target")
		}
	}

	return nil
}

func isCopySourceAllowed(resolvedSource, resolvedRoot string, allowed []string) bool {
	if isAllowedMountSource(resolvedSource, resolvedRoot) {
		return true
	}
	for _, a := range allowed {
		if isAllowedMountSource(resolvedSource, a) {
			return true
		}
	}
	return false
}

func copyPath(fsys *filesystem.Filesystem, log *log.Entry, src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return errors.Wrap(err, "stat source")
	}
	if info.IsDir() {
		return copyDir(fsys, log, src, dst)
	}
	return copyFile(fsys, src, dst, info)
}

func copyFile(fsys *filesystem.Filesystem, src, dst string, info os.FileInfo) error {
	in, err := os.Open(src)
	if err != nil {
		return errors.Wrap(err, "open source")
	}
	defer in.Close()

	if err := fsys.Write(dst, in, info.Size(), info.Mode()); err != nil {
		return errors.Wrap(err, "write destination")
	}
	return nil
}

func copyDir(fsys *filesystem.Filesystem, log *log.Entry, srcRoot, dstRoot string) error {
	return filepath.WalkDir(srcRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcRoot, path)
		if err != nil {
			return errors.Wrap(err, "rel path")
		}
		dest := dstRoot
		if rel != "." {
			dest = filepath.ToSlash(filepath.Join(dstRoot, rel))
		}

		if d.IsDir() {
			if dest == "." || dest == "" {
				return nil
			}
			return fsys.CreateDirectory(filepath.Base(dest), filepath.ToSlash(filepath.Dir(dest)))
		}

		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			log.WithField("path", path).Debug("copy: skipping non-regular file")
			return nil
		}
		return copyFile(fsys, path, dest, info)
	})
}
