package auth

import "slices"

// HasScopes reports whether have holds every scope of want; an empty want lets anyone in (CA-10.3).
func HasScopes(have, want []string) bool {
	for _, s := range want {
		if !slices.Contains(have, s) {
			return false
		}
	}
	return true
}
