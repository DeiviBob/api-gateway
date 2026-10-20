package audit

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// B-44: targets are cut to 128 characters, not bytes, and marked with "…" only when cut; B-46: what
// Postgres cannot store in text, or a control character, becomes U+FFFD.
func TestCA_23_1_TargetIsCutTo128Characters(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"short":     {"orders", "orders"},
		"exactly":   {strings.Repeat("a", 128), strings.Repeat("a", 128)},
		"one more":  {strings.Repeat("a", 129), strings.Repeat("a", 128) + "…"},
		"multibyte": {strings.Repeat("ñ", 200), strings.Repeat("ñ", 128) + "…"},
		"mixed":     {strings.Repeat("a", 127) + "ñññ", strings.Repeat("a", 127) + "ñ…"},
		"NUL":       {"x\x00y", "x\uFFFDy"},             // B-46: Postgres refuses NUL in text
		"invalid":   {"x\xffy\xc3(", "x\uFFFDy\uFFFD("}, // and invalid UTF-8
		"controls":  {"a\nb\tc\u0085d", "a\uFFFDb\uFFFDc\uFFFDd"},
		"cut after": {strings.Repeat("\x00", 200), strings.Repeat("\uFFFD", 128) + "…"},
	} {
		t.Run(name, func(t *testing.T) {
			got := clipTarget(c.in)
			if got != c.want || !utf8.ValidString(got) {
				t.Fatalf("clipTarget = %q; want %q", got, c.want)
			}
		})
	}
}
