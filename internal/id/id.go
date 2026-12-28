package id

import (
	"math/rand"
	"strings"
	"time"
)

const length = 12
const charset = "0123456789abcdefhkmnorsuvwxz"

var randGen = rand.New(rand.NewSource(time.Now().UnixNano()))

// New generates a new random id.
// IDs are 12 characters in length.
func New() string {
	var sb strings.Builder
	for i := 0; i < length; i++ {
		// Pick a random character from the charset
		randomIndex := randGen.Intn(len(charset))
		sb.WriteByte(charset[randomIndex])
	}

	// Return the generated id
	return sb.String()
}

// Valid reports whether id is exactly 12 characters from the SLS charset.
func Valid(id string) bool {
	return len(id) == length && ValidPrefix(id)
}

// ValidPrefix reports whether id is a non-empty prefix of at most 12 characters
// from the SLS charset.
func ValidPrefix(id string) bool {
	if id == "" || len(id) > length {
		return false
	}
	for i := 0; i < len(id); i++ {
		if !strings.ContainsRune(charset, rune(id[i])) {
			return false
		}
	}
	return true
}
