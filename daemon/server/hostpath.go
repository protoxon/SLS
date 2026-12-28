package server

import (
	"io/fs"
	"path/filepath"

	"emperror.dev/errors"
	"github.com/protoxon/sls/daemon/config"
	"github.com/protoxon/sls/daemon/server/filesystem"
)

// resolveServerFolder returns the host path for a Controller server folder.
// The folder must be a local relative path under the configured servers
// directory, including after existing symlinks are resolved.
func resolveServerFolder(folder string) (string, error) {
	cfg := config.Get()
	if cfg == nil || cfg.System.Servers == "" {
		return "", errors.New("server: servers directory is not configured")
	}
	resolved, err := resolveUnderRoot(cfg.System.Servers, folder, false)
	if err != nil {
		return "", errors.Wrapf(ErrInvalidServerConfig, "invalid server folder %q: %s", folder, err.Error())
	}
	return resolved, nil
}

// resolveUnderRoot joins a local relative path under root, resolves existing
// symlinks, and requires the result to stay under root. If allowRoot is false,
// the root itself is rejected.
func resolveUnderRoot(root, rel string, allowRoot bool) (string, error) {
	if rel == "" || !filepath.IsLocal(rel) {
		return "", errors.New("path must be a local relative path")
	}

	cleanRoot, joined, err := joinUnderRoot(root, rel, allowRoot)
	if err != nil {
		return "", err
	}

	resolved, err := resolveExistingPath(joined)
	if err != nil {
		return "", err
	}
	resolvedRoot, err := filepath.EvalSymlinks(cleanRoot)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		resolvedRoot = cleanRoot
	}
	if (!allowRoot && resolved == resolvedRoot) || !filesystem.WithinPath(resolved, resolvedRoot) {
		return "", errors.New("path resolves outside the allowed root")
	}
	return resolved, nil
}

// joinUnderRoot joins rel under root and checks the cleaned absolute paths
// without resolving symlinks.
func joinUnderRoot(root, rel string, allowRoot bool) (string, string, error) {
	cleanRoot, err := filepath.Abs(root)
	if err != nil {
		return "", "", err
	}
	cleanRoot = filepath.Clean(cleanRoot)

	joined, err := filepath.Abs(filepath.Join(cleanRoot, rel))
	if err != nil {
		return "", "", err
	}
	joined = filepath.Clean(joined)
	if (!allowRoot && joined == cleanRoot) || !filesystem.WithinPath(joined, cleanRoot) {
		return "", "", errors.New("path is outside the allowed root")
	}
	return cleanRoot, joined, nil
}

// resolveExistingPath resolves symlinks in p. If p does not exist, the deepest
// existing parent is resolved and the missing suffix is appended.
func resolveExistingPath(p string) (string, error) {
	resolved, err := filepath.EvalSymlinks(p)
	if err == nil {
		return resolved, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}

	existing, missing := p, ""
	for {
		parent := filepath.Dir(existing)
		if parent == existing {
			return p, nil
		}
		missing = filepath.Join(filepath.Base(existing), missing)
		existing = parent
		resolved, err = filepath.EvalSymlinks(existing)
		if err == nil {
			if missing == "." || missing == "" {
				return resolved, nil
			}
			return filepath.Join(resolved, missing), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
}
