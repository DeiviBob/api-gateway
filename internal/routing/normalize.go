package routing

import (
	"errors"
	"net/url"
	"path"
	"strings"
)

// ErrInvalidPath is the 400 `invalid path` of CA-01.8.
var ErrInvalidPath = errors.New("invalid path")

// Normalize takes the escaped path, rejects encoded '/' and '.', and returns it decoded with
// '.', '..' and repeated slashes resolved, without leaving the root (RN-25). Routing and the
// upstream both use this decoded form, so an escape like %61 cannot pick a different route
// than the one the upstream will read.
func Normalize(escaped string) (string, error) {
	lower := strings.ToLower(escaped)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%2e") {
		return "", ErrInvalidPath
	}
	decoded, err := url.PathUnescape(escaped)
	if err != nil {
		return "", ErrInvalidPath
	}
	clean := path.Clean("/" + decoded)
	if clean != "/" && strings.HasSuffix(decoded, "/") {
		clean += "/"
	}
	return clean, nil
}
