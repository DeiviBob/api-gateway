package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/deivi/api-gateway/internal/audit"
	"github.com/deivi/api-gateway/internal/platform/db"
)

// DeleteService removes a service; its routes and API keys go with it by ON DELETE CASCADE, the audit
// trail stays (CA-20.1, RN-15). It returns the id of its audit row.
func (r *Registry) DeleteService(ctx context.Context, name, actor, requestID string) (string, error) {
	return r.serviceWrite(ctx, name, "service.delete", `DELETE FROM services WHERE name = $1 RETURNING NULL::jsonb`, actor, requestID)
}

// DeactivateService takes a service out of the table and keeps its routes; only a register brings it
// back (CA-20.2, CA-20.3, RN-07).
func (r *Registry) DeactivateService(ctx context.Context, name, actor, requestID string) (string, error) {
	return r.serviceWrite(ctx, name, "service.deactivate", `UPDATE services SET is_active = false, deactivated_by = 'manual'
		WHERE name = $1 RETURNING to_jsonb(services.*)`, actor, requestID)
}

// serviceWrite runs a change of one service, returning its row after the change, in the usual
// transaction: lock, change, version bump and audit row. Neither change can nest prefixes (RN-27):
// every route of the service goes or stays.
func (r *Registry) serviceWrite(ctx context.Context, name, action, change, actor, requestID string) (string, error) {
	if !utf8.ValidString(name) || strings.ContainsRune(name, 0) { // Postgres would refuse the query (B-46)
		return "", notFoundError(fmt.Sprintf("service %q not found", name))
	}
	var auditID string
	err := db.InTx(ctx, r.DB, func(tx pgx.Tx) error {
		var before, after []byte
		err := tx.QueryRow(ctx, `SELECT to_jsonb(s.*) FROM services s WHERE name = $1 FOR UPDATE`, name).Scan(&before)
		if err == nil {
			err = tx.QueryRow(ctx, change, name).Scan(&after)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return notFoundError(fmt.Sprintf("service %q not found", name))
		}
		if err != nil {
			return fmt.Errorf("catalog: %s %q: %w", action, name, err)
		}
		if _, err := bumpVersion(ctx, tx); err != nil {
			return err
		}
		auditID, err = audit.Write(ctx, tx, audit.Entry{
			Actor: actor, Action: action, Target: name, Result: audit.ResultOK, RequestID: requestID, Before: before, After: after,
		})
		return err
	})
	return auditID, err
}
