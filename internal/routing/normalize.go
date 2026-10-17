package routing

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
)

// ErrInvalidPath is the 400 `invalid path` of CA-01.8.
var ErrInvalidPath = errors.New("invalid path")

// Normalize takes the escaped path, rejects encoded '/' and '.', and resolves '.', '..' and
// repeated slashes without leaving the root (RN-25). It returns two forms of the same path:
// decoded, for routing, so an escape like %61 cannot pick a different route than the one the
// upstream will read; and escaped (RFC 3986 §6.2.2: unreserved escapes decoded, hex upper-cased,
// raw bytes that are not path characters escaped), for the upstream, because reserved escapes
// like %3B are not equivalent to ';' (H-26). Without %2F both forms have the same segments.
// Raw ';' and '\', %5C and %00 are rejected too: Tomcat and Spring read "..;" as ".." (C-03).
func Normalize(escaped string) (decoded, raw string, err error) {
	var b strings.Builder
	for i := 0; i < len(escaped); i++ {
		c := escaped[i]
		switch {
		case c == '%':
			if i+2 >= len(escaped) {
				return "", "", ErrInvalidPath
			}
			s, err := url.PathUnescape(escaped[i : i+3])
			if err != nil {
				return "", "", ErrInvalidPath
			}
			if d := s[0]; d == '/' || d == '.' || d == '\\' || d == 0 {
				return "", "", ErrInvalidPath
			} else if isUnreserved(d) {
				b.WriteByte(d)
			} else {
				fmt.Fprintf(&b, "%%%02X", d)
			}
			i += 2
		case c == ';' || c == '\\':
			return "", "", ErrInvalidPath
		case isUnreserved(c) || strings.IndexByte("/!$&'()*+,=:@", c) >= 0:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	raw = clean(b.String())
	decoded, err = url.PathUnescape(raw)
	if err != nil {
		return "", "", ErrInvalidPath
	}
	return decoded, raw, nil
}

func clean(p string) string {
	c := path.Clean("/" + p)
	if c != "/" && strings.HasSuffix(p, "/") {
		c += "/"
	}
	return c
}

func isUnreserved(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-._~", c) >= 0
}
