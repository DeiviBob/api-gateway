package audit

import (
	"context"
	"encoding/json"
	"fmt"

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

// Write inserts e inside the caller's transaction, so a change is never saved without its audit row (D-15).
func Write(ctx context.Context, tx pgx.Tx, e Entry) error {
	_, err := tx.Exec(ctx, `INSERT INTO audit_log (actor, action, target, before, after, result, request_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		e.Actor, e.Action, e.Target, e.Before, e.After, e.Result, e.RequestID)
	if err != nil {
		return fmt.Errorf("audit: write %s: %w", e.Action, err)
	}
	return nil
}
