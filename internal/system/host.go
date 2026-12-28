//go:build unix

package system

import (
	"bytes"

	"golang.org/x/sys/unix"
)

// KernelVersion returns the release of the running kernel (e.g. "6.8.0-45-generic").
func KernelVersion() (string, error) {
	var uts unix.Utsname
	if err := unix.Uname(&uts); err != nil {
		return "", err
	}
	release := uts.Release[:]
	if i := bytes.IndexByte(release, 0); i >= 0 {
		release = release[:i]
	}
	return string(release), nil
}
