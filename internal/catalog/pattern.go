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

// cleanSegments reports whether the pattern has no empty, "." or ".." segment, which a normalized path
// never has (RN-25), so a route with one would never match or would take paths it does not name (H-72).
// A trailing "/" is not a segment (CA-01.13).
func cleanSegments(pattern string) bool {
	if pattern == "/" {
		return true
	}
	for _, s := range strings.Split(TrimPatternSlash(pattern), "/")[1:] {
		if s == "" || s == "." || s == ".." {
			return false
		}
	}
	return true
}

// Segment is one "/"-separated part of a pattern: a literal, or a placeholder segment that takes any path
// segment starting with Lit (the text before its first "{"), ending with Suf (the text after its last "}")
// and with at least one character between them; the text between placeholders takes anything (CA-01.10).
type Segment struct {
	Lit, Suf    string
	Placeholder bool
}

// Segments splits a pattern without its trailing "/" (CA-01.13); the first segment is the empty one before
// the leading "/", as in a path.
func Segments(pattern string) []Segment {
	parts := strings.Split(TrimPatternSlash(pattern), "/")
	if len(parts) > 1 && parts[len(parts)-1] == "" { // only the pattern "/"
		parts = parts[:len(parts)-1]
	}
	segs := make([]Segment, len(parts))
	for i, part := range parts {
		segs[i] = Segment{Lit: part}
		if open := strings.IndexByte(part, '{'); open >= 0 {
			segs[i] = Segment{Lit: part[:open], Placeholder: true}
			if end := strings.LastIndexByte(part, '}'); end > open {
				segs[i].Suf = part[end+1:]
			}
		}
	}
	return segs
}

// Matches reports whether the path segment seg falls under s.
func (s *Segment) Matches(seg string) bool {
	if !s.Placeholder {
		return seg == s.Lit
	}
	return len(seg) > len(s.Lit)+len(s.Suf) && strings.HasPrefix(seg, s.Lit) && strings.HasSuffix(seg, s.Suf)
}

// within reports whether every path segment that s takes, t takes too.
func (s Segment) within(t Segment) bool {
	switch {
	case !t.Placeholder:
		return !s.Placeholder && s.Lit == t.Lit
	case !s.Placeholder:
		return t.Matches(s.Lit)
	default: // longer texts around the placeholder, so also longer than t's minimum
		return strings.HasPrefix(s.Lit, t.Lit) && strings.HasSuffix(s.Suf, t.Suf)
	}
}

// meets reports whether some path segment falls under both.
func (s Segment) meets(t Segment) bool {
	switch {
	case !s.Placeholder && !t.Placeholder:
		return s.Lit == t.Lit
	case !t.Placeholder:
		return s.Matches(t.Lit)
	case !s.Placeholder:
		return t.Matches(s.Lit)
	default: // the longer texts on each side, with anything between them, fall under both
		return (strings.HasPrefix(s.Lit, t.Lit) || strings.HasPrefix(t.Lit, s.Lit)) &&
			(strings.HasSuffix(s.Suf, t.Suf) || strings.HasSuffix(t.Suf, s.Suf))
	}
}

// contains reports whether every path that b matches, a matches too (RN-29): b has at least a's segments,
// since a path may have more, and each of them is within a's.
func contains(a, b []Segment) bool {
	if len(b) < len(a) {
		return false
	}
	for i := range a {
		if !b[i].within(a[i]) {
			return false
		}
	}
	return true
}

// ambiguous reports whether some path matches both and neither pattern is strictly inside the other: the
// priority of CA-01.10, or the weight for the same shape (CA-02.1), would choose between them (RN-29).
func ambiguous(a, b []Segment) bool {
	for i := range min(len(a), len(b)) {
		if !a[i].meets(b[i]) {
			return false
		}
	}
	return contains(a, b) == contains(b, a)
}
