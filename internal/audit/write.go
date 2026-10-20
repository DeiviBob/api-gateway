package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// Results of an audited write (CA-23.1).
const (
	ResultOK     = "ok"
	ResultDenied = "denied"
	ResultError  = "error"
)

// Entry is one audit_log row; Before and After are JSON without secrets and may be nil.
type Entry struct {
	Actor, Action, Target, Result, RequestID string
	Before, After                            json.RawMessage
}

// Querier is a pgx.Tx or a *pgxpool.Pool.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Write inserts e inside the caller's transaction, so a change is never saved without its audit row (D-15).
// It returns the row id, which MarkError needs if the table rebuild fails after the commit.
// A rejected write has nothing to be atomic with, so it goes straight to the pool (Store.Write).
func Write(ctx context.Context, tx Querier, e Entry) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO audit_log (actor, action, target, before, after, result, request_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		e.Actor, e.Action, clipTarget(e.Target), e.Before, e.After, e.Result, e.RequestID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("audit: write %s: %w", e.Action, err)
	}
	return id, nil
}

// MarkError turns a committed row to result=error: the change was saved but the table rebuild failed (S-04).
func MarkError(ctx context.Context, tx pgx.Tx, id string) error {
	if _, err := tx.Exec(ctx, `UPDATE audit_log SET result = $2 WHERE id = $1`, id, ResultError); err != nil {
		return fmt.Errorf("audit: mark error: %w", err)
	}
	return nil
}

// maxTarget is the longest target kept: the path comes from the client, and a value past the btree limit
// of audit_log_target_idx (~2.7 kB) would make the INSERT fail and leave the write unaudited (B-44).
const maxTarget = 128

// clipTarget cuts target to maxTarget characters, never in the middle of one, and marks the cut with "…".
// Control characters and invalid UTF-8 become U+FFFD first: Postgres refuses NUL and invalid bytes in
// text, which would fail the INSERT, and a newline could pass for another row in an export (B-46).
func clipTarget(target string) string {
	target = strings.Map(func(r rune) rune { // Map also turns each invalid byte into RuneError
		if unicode.IsControl(r) {
			return utf8.RuneError
		}
		return r
	}, target)
	n := 0
	for i := range target {
		if n == maxTarget {
			return target[:i] + "…"
		}
		n++
	}
	return target
}
