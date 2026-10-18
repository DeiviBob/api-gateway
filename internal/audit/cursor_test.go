package audit

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"
)

func TestCursorRoundTrip(t *testing.T) {
	at := time.Date(2026, 10, 18, 12, 30, 0, 123456000, time.UTC)
	c := Cursor{At: at, ID: "0b9a4c2e-5f0e-4b8e-9c1d-2a3b4c5d6e7f"}
	enc := c.String()
	if want := base64.RawURLEncoding.EncodeToString([]byte("1792326600123456000:" + c.ID)); enc != want {
		t.Fatalf("String() = %q, want %q", enc, want)
	}
	got, err := ParseCursor(enc)
	if err != nil || !got.At.Equal(at) || got.ID != c.ID {
		t.Fatalf("ParseCursor = %+v, %v", got, err)
	}
}

func TestParseCursorRejectsJunk(t *testing.T) {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	for _, in := range []string{
		"", "!!!", enc("123"), enc("abc:0b9a4c2e-5f0e-4b8e-9c1d-2a3b4c5d6e7f"), enc("123:not-a-uuid"),
	} {
		if _, err := ParseCursor(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("ParseCursor(%q) err = %v, want ErrInvalid", in, err)
		}
	}
}
