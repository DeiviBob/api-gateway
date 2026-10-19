package catalog

import "testing"

func TestRN_29_ContainsAndAmbiguous(t *testing.T) {
	for _, c := range []struct {
		a, b                string
		aHasB, bHasA, ambig bool
	}{
		{"/users/{id}", "/users/me", true, false, false},        // a literal inside a placeholder
		{"/r/{id}", "/r/{id}.pdf", true, false, false},          // text after "}" narrows it
		{"/x/{id}", "/x/{id}/orders", true, false, false},       // more segments narrow it
		{"/v{n}", "/v1{n}", true, false, false},                 // a longer text before "{"
		{"/x/{id}", "/x/{userId}/", true, true, true},           // the same shape: the weight, not the auth, splits them
		{"/r/{id}", "/r/{a}.{b}", true, true, true},             // H-68: the same paths, another shape
		{"/users/me", "/users/{id}/orders", false, false, true}, // /users/me/orders matches both
		{"/a.{x}", "/{x}.b", false, false, true},                // a.b matches both
		{"/a{x}", "/b{x}", false, false, false},                 // no path matches both
		{"/f/{n}.json", "/f/{n}.xml", false, false, false},      // nor here: the texts after "}" clash
		{"/x/{id}", "/y/{id}", false, false, false},
		{"/x/me", "/x/you", false, false, false},
		{"/", "/x", true, false, false},                   // "/" takes every path
		{"/x/{z}a", "/x/{a}-{b}-{c}", false, true, false}, // the text between placeholders takes anything
		{"/p/{a}-{b}x", "/p/{a}.{b}x", true, true, true},
	} {
		a, b := Segments(c.a), Segments(c.b)
		if got := contains(a, b); got != c.aHasB {
			t.Errorf("contains(%s, %s) = %v", c.a, c.b, got)
		}
		if got := contains(b, a); got != c.bHasA {
			t.Errorf("contains(%s, %s) = %v", c.b, c.a, got)
		}
		if got := ambiguous(a, b); got != c.ambig {
			t.Errorf("ambiguous(%s, %s) = %v", c.a, c.b, got)
		}
		if got := ambiguous(b, a); got != c.ambig {
			t.Errorf("ambiguous(%s, %s) = %v", c.b, c.a, got)
		}
	}
}

func TestCA_18_2_CleanSegments(t *testing.T) {
	for p, want := range map[string]bool{
		"/": true, "/x": true, "/x/": true, "/x/{id}/": true,
		"//": false, "/x//": false, "/x//y": false, "/x/./y": false, "/x/..": false, "/x/../y": false, "/.": false,
	} {
		if got := cleanSegments(p); got != want {
			t.Errorf("cleanSegments(%q) = %v", p, got)
		}
	}
}
