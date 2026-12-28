package system

import (
	"crypto/sha1"
	"encoding/hex"
	"io"

	shared "github.com/protoxon/sls/internal/system"
)

type AtomicBool = shared.AtomicBool
type AtomicString = shared.AtomicString

func FirstNotEmpty(v ...string) string { return shared.FirstNotEmpty(v...) }

func MustInt(v string) int { return shared.MustInt(v) }

func ScanReader(r io.Reader, callback func(line []byte)) error {
	return shared.ScanReader(r, callback)
}

func FormatBytes[T int | int16 | int32 | int64 | uint | uint16 | uint32 | uint64](b T) string {
	return shared.FormatBytes(b)
}

func NewAtomicBool(v bool) *AtomicBool { return shared.NewAtomicBool(v) }

func NewAtomicString(v string) *AtomicString { return shared.NewAtomicString(v) }

// PathId generates an id given a folder path
func PathId(target string) string {
	h := sha1.Sum([]byte(target))
	return hex.EncodeToString(h[:])[:8]
}
