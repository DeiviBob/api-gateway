package apikeys

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/deivi/api-gateway/internal/audit"
	"github.com/deivi/api-gateway/internal/platform/db"
)

// DefaultGrace is how long the old key keeps working after a rotation (fuente §8).
const DefaultGrace = 86400 * time.Second

// Rotate issues a new key with the old one's name, scopes, service, limit and expiry, and makes the old
// one expire after the grace (or keeps an earlier expiry); a revoked or missing key is ErrNotFound
// (CA-22.1 to CA-22.3). graceSeconds nil means DefaultGrace.
func (s *Store) Rotate(ctx context.Context, id string, graceSeconds *int, actor, requestID string) (Created, error) {
	grace := DefaultGrace
	if graceSeconds != nil {
		if *graceSeconds < 0 {
			return Created{}, invalidError("invalid grace_seconds")
		}
		grace = time.Duration(*graceSeconds) * time.Second
	}
	if !validID(id) {
		return Created{}, ErrNotFound
	}
	key, hash, err := generate()
	if err != nil {
		return Created{}, fmt.Errorf("apikeys: generate: %w", err)
	}
	var newID, oldHash string
	err = db.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		var before, oldAfter, newAfter []byte
		err := tx.QueryRow(ctx, `SELECT key_hash, to_jsonb(k) - 'key_hash' FROM api_keys k WHERE id = $1 AND is_active FOR UPDATE`, id).
			Scan(&oldHash, &before)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err == nil {
			err = tx.QueryRow(ctx, `INSERT INTO api_keys (key_hash, service_id, name, scopes, rate_limit_rpm, expires_at, rotated_from)
				SELECT $2, service_id, name, scopes, rate_limit_rpm, expires_at, id FROM api_keys WHERE id = $1
				RETURNING id, to_jsonb(api_keys.*) - 'key_hash'`, id, hash).Scan(&newID, &newAfter)
		}
		if err == nil {
			// least() skips NULL: a key that never expired gets the grace; an earlier expiry stays (CA-22.2).
			err = tx.QueryRow(ctx, `UPDATE api_keys SET expires_at = least(expires_at, $2) WHERE id = $1
				RETURNING to_jsonb(api_keys.*) - 'key_hash'`, id, s.Now().Add(grace)).Scan(&oldAfter)
		}
		if err != nil {
			return fmt.Errorf("apikeys: rotate: %w", err)
		}
		after := fmt.Appendf(nil, `{"old":%s,"new":%s}`, oldAfter, newAfter)
		_, err = audit.Write(ctx, tx, audit.Entry{Actor: actor, Action: "apikey.rotate", Target: id, Result: audit.ResultOK, RequestID: requestID, Before: before, After: after})
		return err
	})
	if err != nil {
		return Created{}, err
	}
	s.invalidateCache(ctx, oldHash, id)
	return Created{ID: newID, Key: key, Warning: Warning}, nil
}
