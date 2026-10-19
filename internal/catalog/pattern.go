package catalog

import "strings"

// TrimPatternSlash drops the trailing "/" of a path_pattern, which counts neither for matching nor for its
// shape nor for RN-27 (CA-01.13, C-07); the pattern "/" stays as it is.
func TrimPatternSlash(pattern string) string {
	if len(pattern) > 1 {
		return strings.TrimSuffix(pattern, "/")
	}
	return pattern
}

// PatternShape is the pattern without its trailing "/" and without the names of its placeholders: two
// routes with the same shape are the same pattern, split by weight (CA-02.1) and duplicates for CA-18.3.
func PatternShape(pattern string) string {
	var b strings.Builder
	b.Grow(len(pattern))
	inside := false
	for _, c := range []byte(TrimPatternSlash(pattern)) {
		switch {
		case c == '{':
			inside = true
			b.WriteString("{}")
		case c == '}':
			inside = false
		case !inside:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// validBraces reports whether every "{" of the pattern is closed by a "}" in its own segment, without
// nesting, and no "}" appears without its "{" (CA-18.2, CA-17.5).
func validBraces(pattern string) bool {
	inside := false
	for _, c := range []byte(pattern) {
		switch c {
		case '{':
			if inside {
				return false
			}
			inside = true
		case '}':
			if !inside {
				return false
			}
			inside = false
		case '/':
			if inside {
				return false
			}
		}
	}
	return !inside
}
