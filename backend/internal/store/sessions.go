package store

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Session row.
type Session struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash []byte
	UserAgent *string
	IP        *string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// CreateSessionParams ...
type CreateSessionParams struct {
	UserID    uuid.UUID
	TokenHash []byte
	UserAgent *string
	IP        *netip.Addr
	ExpiresAt time.Time
}

// CreateSession inserts a session row.
func (s *Store) CreateSession(ctx context.Context, p CreateSessionParams) (*Session, error) {
	const q = `
		INSERT INTO sessions (user_id, token_hash, user_agent, ip, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, user_id, token_hash, user_agent, host(ip)::text, expires_at, created_at
	`
	var sess Session
	var ip *string
	err := s.DB.QueryRow(ctx, q, p.UserID, p.TokenHash, p.UserAgent, ipToString(p.IP), p.ExpiresAt).
		Scan(&sess.ID, &sess.UserID, &sess.TokenHash, &sess.UserAgent, &ip, &sess.ExpiresAt, &sess.CreatedAt)
	if err != nil {
		return nil, err
	}
	sess.IP = ip
	return &sess, nil
}

// GetSessionByTokenHash returns the session if present and not expired.
func (s *Store) GetSessionByTokenHash(ctx context.Context, tokenHash []byte) (*Session, error) {
	const q = `
		SELECT id, user_id, token_hash, user_agent, host(ip)::text, expires_at, created_at
		  FROM sessions
		 WHERE token_hash = $1 AND expires_at > now()
	`
	var sess Session
	var ip *string
	err := s.DB.QueryRow(ctx, q, tokenHash).
		Scan(&sess.ID, &sess.UserID, &sess.TokenHash, &sess.UserAgent, &ip, &sess.ExpiresAt, &sess.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sess.IP = ip
	return &sess, nil
}

// DeleteSession removes a session by token hash.
func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

// PurgeExpiredSessions deletes all expired sessions.
func (s *Store) PurgeExpiredSessions(ctx context.Context) (int64, error) {
	tag, err := s.DB.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now()`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ipToString converts a netip.Addr to a string ptr suitable for inet column,
// or nil if zero.
func ipToString(a *netip.Addr) any {
	if a == nil || !a.IsValid() {
		return nil
	}
	s := a.String()
	return s
}
