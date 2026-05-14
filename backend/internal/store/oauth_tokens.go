package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// OAuthAccount row.
type OAuthAccount struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	Provider    string
	ProviderUID string
	Email       *string
	CreatedAt   time.Time
}

// LinkOAuthParams ...
type LinkOAuthParams struct {
	UserID      uuid.UUID
	Provider    string
	ProviderUID string
	Email       *string
}

// LinkOAuth inserts (or no-ops on conflict).
func (s *Store) LinkOAuth(ctx context.Context, p LinkOAuthParams) error {
	const q = `
		INSERT INTO oauth_accounts (user_id, provider, provider_uid, email)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (provider, provider_uid) DO NOTHING
	`
	_, err := s.DB.Exec(ctx, q, p.UserID, p.Provider, p.ProviderUID, p.Email)
	return err
}

// GetOAuth fetches an oauth account.
func (s *Store) GetOAuth(ctx context.Context, provider, providerUID string) (*OAuthAccount, error) {
	const q = `
		SELECT id, user_id, provider, provider_uid, email, created_at
		  FROM oauth_accounts
		 WHERE provider = $1 AND provider_uid = $2
	`
	var a OAuthAccount
	err := s.DB.QueryRow(ctx, q, provider, providerUID).Scan(
		&a.ID, &a.UserID, &a.Provider, &a.ProviderUID, &a.Email, &a.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// ----- email verification & password reset (single-use tokens) -----

// CreateVerificationToken stores a token hash for a user; expires_at controls lifetime.
func (s *Store) CreateVerificationToken(ctx context.Context, userID uuid.UUID, tokenHash []byte, expiresAt time.Time) error {
	_, err := s.DB.Exec(ctx,
		`INSERT INTO email_verifications (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		userID, tokenHash, expiresAt,
	)
	return err
}

// ConsumeVerificationToken marks the token used and returns the user id.
func (s *Store) ConsumeVerificationToken(ctx context.Context, tokenHash []byte) (uuid.UUID, error) {
	const q = `
		UPDATE email_verifications
		   SET used_at = now()
		 WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		RETURNING user_id
	`
	var uid uuid.UUID
	err := s.DB.QueryRow(ctx, q, tokenHash).Scan(&uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errors.New("invalid or expired token")
	}
	return uid, err
}

// CreatePasswordReset ...
func (s *Store) CreatePasswordReset(ctx context.Context, userID uuid.UUID, tokenHash []byte, expiresAt time.Time) error {
	_, err := s.DB.Exec(ctx,
		`INSERT INTO password_resets (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		userID, tokenHash, expiresAt,
	)
	return err
}

// ConsumePasswordReset ...
func (s *Store) ConsumePasswordReset(ctx context.Context, tokenHash []byte) (uuid.UUID, error) {
	const q = `
		UPDATE password_resets
		   SET used_at = now()
		 WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		RETURNING user_id
	`
	var uid uuid.UUID
	err := s.DB.QueryRow(ctx, q, tokenHash).Scan(&uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errors.New("invalid or expired token")
	}
	return uid, err
}
