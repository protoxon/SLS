package filesystem

import (
	"fmt"
	"strings"

	"emperror.dev/errors"
)

type ErrorCode string

const (
	ErrCodeIsDirectory    ErrorCode = "E_ISDIR"
	ErrCodeDiskSpace      ErrorCode = "E_NODISK"
	ErrCodePathResolution ErrorCode = "E_BADPATH"
	ErrCodeNotRegular     ErrorCode = "E_NOTREG"
	ErrCodeUnknownError   ErrorCode = "E_UNKNOWN"
)

var (
	// ErrBadPathResolution is matched when a path resolves outside the server root.
	ErrBadPathResolution = errors.New("bad path resolution")
	// ErrNotRegular is matched when a file operation encounters a non-regular file
	// such as a named pipe, socket, or device.
	ErrNotRegular = errors.New("not a regular file")
)

type Error struct {
	code ErrorCode
	// Contains the underlying error leading to this. This value may or may not be
	// present, it is entirely dependent on how this error was triggered.
	err error
	// This contains the value of the final destination that triggered this specific
	// error event.
	resolved string
	// This value is generally only present on errors stemming from a path resolution
	// error. For everything else you should be setting and reading the resolved path
	// value which will be far more useful.
	path string
}

// newFilesystemError returns a new error instance with a stack trace associated.
func newFilesystemError(code ErrorCode, err error) error {
	if err != nil {
		return errors.WithStackDepth(&Error{code: code, err: err}, 1)
	}
	return errors.WithStackDepth(&Error{code: code}, 1)
}

// Code returns the ErrorCode for this specific error instance.
func (e *Error) Code() ErrorCode {
	return e.code
}

// Is supports errors.Is matching against sentinel filesystem errors.
func (e *Error) Is(target error) bool {
	switch target {
	case ErrBadPathResolution:
		return e.code == ErrCodePathResolution
	case ErrNotRegular:
		return e.code == ErrCodeNotRegular
	default:
		return false
	}
}

// Returns a human-readable error string to identify the Error by.
func (e *Error) Error() string {
	switch e.code {
	case ErrCodeIsDirectory:
		return fmt.Sprintf("filesystem: cannot perform action: [%s] is a directory", e.resolved)
	case ErrCodeDiskSpace:
		return "filesystem: not enough disk space"
	case ErrCodeNotRegular:
		return fmt.Sprintf("filesystem: cannot perform action: [%s] is not a regular file", e.resolved)
	case ErrCodePathResolution:
		r := e.resolved
		if r == "" {
			r = "<empty>"
		}
		return fmt.Sprintf("filesystem: server path [%s] resolves to a location outside the server root: %s", e.path, r)
	case ErrCodeUnknownError:
		fallthrough
	default:
		return fmt.Sprintf("filesystem: an error occurred: %s", e.Unwrap())
	}
}

// Unwrap returns the underlying cause of this filesystem error. In some causes
// there may not be a cause present, in which case nil will be returned.
func (e *Error) Unwrap() error {
	return e.err
}

// IsErrorCode checks if "err" is a filesystem Error type. If so, it will then
// drop in and check that the error code is the same as the provided ErrorCode
// passed in "code".
func IsErrorCode(err error, code ErrorCode) bool {
	var fserr *Error
	if err != nil && errors.As(err, &fserr) {
		return fserr.code == code
	}
	return false
}

// NewBadPathResolution returns a new BadPathResolution error.
func NewBadPathResolution(path string, resolved string) error {
	return errors.WithStackDepth(&Error{code: ErrCodePathResolution, path: path, resolved: resolved}, 1)
}

// mapRootError translates os.Root containment errors into a Filesystem
// ErrCodePathResolution error so callers and HTTP middleware can identify them
// consistently.
func mapRootError(p string, err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "path escapes from parent") {
		return &Error{
			code:     ErrCodePathResolution,
			path:     p,
			resolved: p,
			err:      err,
		}
	}
	return err
}
