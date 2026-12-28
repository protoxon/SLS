package filesystem

import (
	"os"
)

// StatInfo returns os.FileInfo for p (following symlinks inside the root) without
// opening the file or detecting its MIME type.
func (fs *Filesystem) StatInfo(p string) (os.FileInfo, error) {
	clean, err := cleanRelative(p)
	if err != nil {
		return nil, err
	}
	root, err := fs.openRoot()
	if err != nil {
		return nil, err
	}
	info, err := root.Stat(clean)
	return info, mapRootError(p, err)
}
