package system

import (
	"crypto/rand"
	"encoding/base64"

	"github.com/fatih/color"
	shared "github.com/protoxon/sls/internal/system"
)

// Red color for log formatting
var Red = color.New(color.FgHiRed).SprintFunc()

type AtomicBool = shared.AtomicBool
type AtomicString = shared.AtomicString

// GenerateKey returns a simple encoded string.
func GenerateKey() (string, error) {
	b := make([]byte, 32) // 256 bits
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
