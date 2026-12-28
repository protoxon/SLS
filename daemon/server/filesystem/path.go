package filesystem

import (
	"path/filepath"
	"strings"
)

func WithinPath(path string, root string) bool {
	path = filepath.Clean(path)
	root = filepath.Clean(root)

	if path == root {
		return true
	}

	if !strings.HasSuffix(root, string(filepath.Separator)) {
		root = root + string(filepath.Separator)
	}

	return strings.HasPrefix(path, root)
}
