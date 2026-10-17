package routing

import (
	"errors"
	"path"
	"strings"
)

// ErrInvalidPath is the 400 `invalid path` of CA-01.8.
var ErrInvalidPath = errors.New("invalid path")

// Normalize resolves '.', '..' and repeated slashes without leaving the root (RN-25).
// It takes the escaped path and rejects encoded '/' and '.'.
func Normalize(escaped string) (string, error) {
	lower := strings.ToLower(escaped)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%2e") {
		return "", ErrInvalidPath
	}
	clean := path.Clean("/" + escaped)
	if clean != "/" && strings.HasSuffix(escaped, "/") {
		clean += "/"
	}
	return clean, nil
}
