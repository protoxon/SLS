//go:build windows

package system

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// KernelVersion returns the Windows version as major.minor.build.
func KernelVersion() (string, error) {
	major, minor, build := windows.RtlGetNtVersionNumbers()
	return fmt.Sprintf("%d.%d.%d", major, minor, build), nil
}
