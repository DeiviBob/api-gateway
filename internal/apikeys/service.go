package apikeys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/deivi/api-gateway/internal/audit"
	"github.com/deivi/api-gateway/internal/platform/db"
)

// Warning goes with every key shown in clear (CA-21.1).
const Warning = "Store this key now. It will never be shown again."

// foreignKeyViolation is the SQLSTATE of a service_id that does not exist.
const foreignKeyViolation = "23503"

// CreateInput is the body of POST /gateway/apikeys.
type CreateInput struct {
	Name         string     `json:"name"`
	ServiceID    *string    `json:"service_id"`
	Scopes       []string   `json:"scopes"`
	RateLimitRPM int        `json:"rate_limit_rpm"`
	ExpiresAt    *time.Time `json:"expires_at"`
}

// Created is the only answer that carries the key in clear.
type Created struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Warning string `json:"warning"`
}

func (in *CreateInput) validate(now time.Time) error {
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case in.Name == "":
		return invalidError("invalid request body") // a missing required field (fuente §8)
	case in.ServiceID != nil && !validID(*in.ServiceID):
		return invalidError("invalid service_id")
	case in.ExpiresAt != nil && !in.ExpiresAt.After(now):
		return invalidError("invalid expires_at: must be in the future")
	case in.RateLimitRPM < 0:
		return invalidError("invalid rate_limit_rpm")
	case slices.ContainsFunc(in.Scopes, func(s string) bool { return strings.TrimSpace(s) == "" }):
		return invalidError("invalid scopes")
	}
	if in.Scopes == nil {
		in.Scopes = []string{}
	}
	return nil
}

func validID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}

// Create stores a new key's hash with its audit row and returns the key in clear, once (CA-21.1).
func (s *Store) Create(ctx context.Context, in CreateInput, actor, requestID string) (Created, error) {
	if err := in.validate(s.Now()); err != nil {
		return Created{}, err
	}
	key, hash, err := generate()
	if err != nil {
		return Created{}, fmt.Errorf("apikeys: generate: %w", err)
	}
	var id string
	err = db.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		var after []byte
		err := tx.QueryRow(ctx, `INSERT INTO api_keys (key_hash, service_id, name, scopes, rate_limit_rpm, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id, to_jsonb(api_keys.*) - 'key_hash'`,
			hash, in.ServiceID, in.Name, in.Scopes, in.RateLimitRPM, in.ExpiresAt).Scan(&id, &after)
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == foreignKeyViolation {
			return invalidError("invalid service_id: service not found") // CA-21.2
		}
		if err != nil {
			return fmt.Errorf("apikeys: insert: %w", err)
		}
		_, err = audit.Write(ctx, tx, audit.Entry{Actor: actor, Action: "apikey.create", Target: id, Result: audit.ResultOK, RequestID: requestID, After: after})
		return err
	})
	if err != nil {
		return Created{}, err
	}
	return Created{ID: id, Key: key, Warning: Warning}, nil
}

// List returns every key, newest first, without key or hash; [] when there are none (CA-21.3).
func (s *Store) List(ctx context.Context) ([]Key, error) {
	var raw []byte
	err := s.DB.QueryRow(ctx, `SELECT coalesce(json_agg(k ORDER BY k.created_at DESC, k.id DESC), '[]') FROM (`+keyView+`) k`).Scan(&raw)
	if err != nil {
		return nil, fmt.Errorf("apikeys: list: %w", err)
	}
	var keys []Key
	if err := json.Unmarshal(raw, &keys); err != nil {
		return nil, fmt.Errorf("apikeys: decode list: %w", err)
	}
	for i := range keys {
		keys[i].utc()
	}
	return keys, nil
}

// Revoke marks a key inactive (the row stays) and drops its cache entry, so it fails at once (CA-21.4, CA-09.7).
func (s *Store) Revoke(ctx context.Context, id, actor, requestID string) error {
	if !validID(id) {
		return ErrNotFound // a malformed id is just a missing key (fuente §8)
	}
	var hash string
	err := db.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		var before, after []byte
		err := tx.QueryRow(ctx, `SELECT key_hash, to_jsonb(k) - 'key_hash' FROM api_keys k WHERE id = $1 FOR UPDATE`, id).Scan(&hash, &before)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err == nil {
			err = tx.QueryRow(ctx, `UPDATE api_keys SET is_active = false WHERE id = $1 RETURNING to_jsonb(api_keys.*) - 'key_hash'`, id).Scan(&after)
		}
		if err != nil {
			return fmt.Errorf("apikeys: revoke: %w", err)
		}
		_, err = audit.Write(ctx, tx, audit.Entry{Actor: actor, Action: "apikey.revoke", Target: id, Result: audit.ResultOK, RequestID: requestID, Before: before, After: after})
		return err
	})
	if err != nil {
		return err
	}
	s.invalidateCache(ctx, hash, id)
	return nil
}
