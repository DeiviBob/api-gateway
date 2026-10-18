package audit

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"uuid"
)

// ErrInvalid marks a query the caller got wrong (400).
var ErrInvalid = errors.New("invalid audit query")

// Cursor points at the last row of a page; the next page starts right after it in (at DESC, id DESC) order.
type Cursor struct {
	At time.Time
	ID string
}

// String encodes the cursor as base64url(at_unix_nanos:id) (§7.1).
func (c Cursor) String() string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.At.UnixNano(), 10) + ":" + c.ID))
}

// ParseCursor decodes a next_cursor; anything else is ErrInvalid.
func ParseCursor(s string) (Cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Cursor{}, fmt.Errorf("%w: cursor", ErrInvalid)
	}
	nanos, id, ok := strings.Cut(string(raw), ":")
	n, err := strconv.ParseInt(nanos, 10, 64)
	if !ok || err != nil {
		return Cursor{}, fmt.Errorf("%w: cursor", ErrInvalid)
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		return Cursor{}, fmt.Errorf("%w: cursor", ErrInvalid)
	}
	return Cursor{At: time.Unix(0, n).UTC(), ID: parsed.String()}, nil
}
