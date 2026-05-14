package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// User represents a row of `users`.
type User struct {
	ID              uuid.UUID
	Email           string
	PasswordHash    *string
	Name            *string
	Role            string
	EmailVerified   bool
	Status          string
	ReferralCode    *string
	ReferredBy      *uuid.UUID
	ReferredViaCode *string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// CreateUserParams ....
type CreateUserParams struct {
	Email           string
	PasswordHash    *string
	Name            *string
	ReferralCode    string
	ReferredBy      *uuid.UUID
	ReferredViaCode *string
	EmailVerified   bool
}

// ErrDuplicate is returned when a unique constraint is violated.
var ErrDuplicate = errors.New("duplicate")

// CreateUser inserts a new user.
func (s *Store) CreateUser(ctx context.Context, p CreateUserParams) (*User, error) {
	const q = `
		INSERT INTO users (email, password_hash, name, referral_code, referred_by, referred_via_code, email_verified)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, email, password_hash, name, role, email_verified, status,
		          referral_code, referred_by, referred_via_code, created_at, updated_at
	`
	var u User
	err := s.DB.QueryRow(ctx, q,
		p.Email, p.PasswordHash, p.Name, p.ReferralCode, p.ReferredBy, p.ReferredViaCode, p.EmailVerified,
	).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.Role, &u.EmailVerified, &u.Status,
		&u.ReferralCode, &u.ReferredBy, &u.ReferredViaCode, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrDuplicate
		}
		return nil, err
	}
	return &u, nil
}

// GetUserByEmail returns user by email or nil.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	const q = `
		SELECT id, email, password_hash, name, role, email_verified, status,
		       referral_code, referred_by, referred_via_code, created_at, updated_at
		  FROM users WHERE email = $1
	`
	var u User
	err := s.DB.QueryRow(ctx, q, email).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.Role, &u.EmailVerified, &u.Status,
		&u.ReferralCode, &u.ReferredBy, &u.ReferredViaCode, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// GetUserByID returns user by id.
func (s *Store) GetUserByID(ctx context.Context, id uuid.UUID) (*User, error) {
	const q = `
		SELECT id, email, password_hash, name, role, email_verified, status,
		       referral_code, referred_by, referred_via_code, created_at, updated_at
		  FROM users WHERE id = $1
	`
	var u User
	err := s.DB.QueryRow(ctx, q, id).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.Role, &u.EmailVerified, &u.Status,
		&u.ReferralCode, &u.ReferredBy, &u.ReferredViaCode, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// GetUserByReferralCode returns user that owns the given referral_code.
func (s *Store) GetUserByReferralCode(ctx context.Context, code string) (*User, error) {
	const q = `
		SELECT id, email, password_hash, name, role, email_verified, status,
		       referral_code, referred_by, referred_via_code, created_at, updated_at
		  FROM users WHERE referral_code = $1
	`
	var u User
	err := s.DB.QueryRow(ctx, q, code).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.Role, &u.EmailVerified, &u.Status,
		&u.ReferralCode, &u.ReferredBy, &u.ReferredViaCode, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// MarkEmailVerified flips email_verified to true.
func (s *Store) MarkEmailVerified(ctx context.Context, id uuid.UUID) error {
	_, err := s.DB.Exec(ctx, `UPDATE users SET email_verified = true, updated_at = now() WHERE id = $1`, id)
	return err
}

// UpdatePassword sets the password hash for a user.
func (s *Store) UpdatePassword(ctx context.Context, id uuid.UUID, hash string) error {
	_, err := s.DB.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`, id, hash)
	return err
}

// EnsureWalletForUser inserts an empty wallet row if missing.
func (s *Store) EnsureWalletForUser(ctx context.Context, userID uuid.UUID) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO wallets (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID)
	return err
}
