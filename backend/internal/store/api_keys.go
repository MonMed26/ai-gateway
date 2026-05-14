package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// APIKey row (sans secret).
type APIKey struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Name       string
	Prefix     string
	LastUsedAt *time.Time
	RevokedAt  *time.Time
	CreatedAt  time.Time
}

// CreateAPIKeyParams ...
type CreateAPIKeyParams struct {
	UserID  uuid.UUID
	Name    string
	Prefix  string
	KeyHash []byte
}

// CreateAPIKey inserts an API key row.
func (s *Store) CreateAPIKey(ctx context.Context, p CreateAPIKeyParams) (*APIKey, error) {
	const q = `
		INSERT INTO api_keys (user_id, name, prefix, key_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING id, user_id, name, prefix, last_used_at, revoked_at, created_at
	`
	var k APIKey
	err := s.DB.QueryRow(ctx, q, p.UserID, p.Name, p.Prefix, p.KeyHash).Scan(
		&k.ID, &k.UserID, &k.Name, &k.Prefix, &k.LastUsedAt, &k.RevokedAt, &k.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &k, nil
}

// ListAPIKeys returns active+revoked keys for a user (no secrets).
func (s *Store) ListAPIKeys(ctx context.Context, userID uuid.UUID) ([]APIKey, error) {
	const q = `
		SELECT id, user_id, name, prefix, last_used_at, revoked_at, created_at
		  FROM api_keys
		 WHERE user_id = $1
		 ORDER BY created_at DESC
	`
	rows, err := s.DB.Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIKey
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(
			&k.ID, &k.UserID, &k.Name, &k.Prefix, &k.LastUsedAt, &k.RevokedAt, &k.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// RevokeAPIKey marks a key as revoked. Idempotent.
func (s *Store) RevokeAPIKey(ctx context.Context, userID, keyID uuid.UUID) error {
	_, err := s.DB.Exec(ctx,
		`UPDATE api_keys SET revoked_at = now() WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`,
		keyID, userID,
	)
	return err
}

// LookupAPIKeyByHash returns the API key (with user_id) for a non-revoked hash.
// Used by the gateway middleware on every request.
func (s *Store) LookupAPIKeyByHash(ctx context.Context, hash []byte) (*APIKey, error) {
	const q = `
		SELECT id, user_id, name, prefix, last_used_at, revoked_at, created_at
		  FROM api_keys
		 WHERE key_hash = $1 AND revoked_at IS NULL
	`
	var k APIKey
	err := s.DB.QueryRow(ctx, q, hash).Scan(
		&k.ID, &k.UserID, &k.Name, &k.Prefix, &k.LastUsedAt, &k.RevokedAt, &k.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &k, nil
}

// TouchAPIKey updates last_used_at. Best-effort, errors swallowed by callers.
func (s *Store) TouchAPIKey(ctx context.Context, id uuid.UUID) error {
	_, err := s.DB.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = $1`, id)
	return err
}
