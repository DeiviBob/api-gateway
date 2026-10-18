package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Page sizes of GET /gateway/audit (CA-23.4).
const (
	DefaultLimit = 100
	MaxLimit     = 1000
)

// Filter selects rows; empty strings and zero times do not filter. From and To are inclusive.
type Filter struct {
	Actor, Action, Target string
	From, To              time.Time
	Limit                 int     // 1..MaxLimit
	After                 *Cursor // nil = first page
}

// Item is one row as the API shows it (fuente §3).
type Item struct {
	ID        string          `json:"id"`
	At        time.Time       `json:"at"`
	Actor     string          `json:"actor"`
	Action    string          `json:"action"`
	Target    string          `json:"target"`
	Before    json.RawMessage `json:"before"`
	After     json.RawMessage `json:"after"`
	Result    string          `json:"result"`
	RequestID string          `json:"request_id"`
}

// Page is the answer of GET /gateway/audit; NextCursor is nil on the last page (CA-23.3).
type Page struct {
	Items      []Item  `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

// Store writes rejected writes and reads the log.
type Store struct{ db Querier }

// NewStore returns a Store over db (the pool).
func NewStore(db Querier) *Store { return &Store{db} }

// Write inserts a row on its own, for writes that were rejected before reaching a transaction (D-15).
func (s *Store) Write(ctx context.Context, e Entry) error {
	_, err := Write(ctx, s.db, e)
	return err
}

// Query returns the rows matching f, newest first, walking the (at DESC, id DESC) index (§6).
func (s *Store) Query(ctx context.Context, f Filter) (Page, error) {
	var (
		where []string
		args  []any
	)
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	for _, c := range [...]struct{ col, v string }{{"actor", f.Actor}, {"action", f.Action}, {"target", f.Target}} {
		if c.v != "" {
			where = append(where, c.col+" = "+arg(c.v))
		}
	}
	if !f.From.IsZero() {
		where = append(where, "at >= "+arg(f.From))
	}
	if !f.To.IsZero() {
		where = append(where, "at <= "+arg(f.To))
	}
	if f.After != nil {
		where = append(where, fmt.Sprintf("(at, id) < (%s, %s::uuid)", arg(f.After.At), arg(f.After.ID)))
	}
	sql := `SELECT id, at, actor, action, target, before, after, result, request_id FROM audit_log`
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	// One extra row tells whether there is a next page.
	sql += " ORDER BY at DESC, id DESC LIMIT " + arg(f.Limit+1)

	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return Page{}, fmt.Errorf("audit: query: %w", err)
	}
	defer rows.Close()
	page := Page{Items: []Item{}}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.At, &it.Actor, &it.Action, &it.Target, &it.Before, &it.After, &it.Result, &it.RequestID); err != nil {
			return Page{}, fmt.Errorf("audit: scan: %w", err)
		}
		it.At = it.At.UTC()
		page.Items = append(page.Items, it)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("audit: query: %w", err)
	}
	if len(page.Items) > f.Limit {
		page.Items = page.Items[:f.Limit]
		last := page.Items[f.Limit-1]
		next := Cursor{At: last.At, ID: last.ID}.String()
		page.NextCursor = &next
	}
	return page, nil
}
