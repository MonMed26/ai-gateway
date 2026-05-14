// Package auth implements user authentication: registration, login, sessions,
// password reset, email verification, and Google OAuth.
package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/ai-gateway/backend/internal/crypto"
	"github.com/ai-gateway/backend/internal/store"
	"github.com/google/uuid"
)

// Common errors. Handlers translate these to HTTP responses.
var (
	ErrEmailTaken         = errors.New("email already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUserSuspended      = errors.New("user suspended")
)

// Service provides auth operations.
type Service struct {
	Store           *store.Store
	SessionTTL      time.Duration
	NowFn           func() time.Time
	ReferralEnabled bool
}

// New constructs a Service.
func New(s *store.Store, sessionTTL time.Duration) *Service {
	return &Service{
		Store:           s,
		SessionTTL:      sessionTTL,
		NowFn:           time.Now,
		ReferralEnabled: true,
	}
}

// RegisterParams represents a register request.
type RegisterParams struct {
	Email           string
	Password        string
	Name            string
	ReferralCodeRef string // ?ref=xxx cookie or query — not the user's own code
	UserAgent       string
	IP              *netip.Addr
}

// RegisterResult ...
type RegisterResult struct {
	User           *store.User
	NeedsEmailCode bool
}

// Register creates a user with email+password, generates a unique referral_code,
// links to the referrer if a code is provided, ensures wallet, and returns the user.
func (s *Service) Register(ctx context.Context, p RegisterParams) (*RegisterResult, error) {
	email := normalizeEmail(p.Email)
	if email == "" || p.Password == "" {
		return nil, errors.New("email and password are required")
	}
	if existing, err := s.Store.GetUserByEmail(ctx, email); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, ErrEmailTaken
	}

	hash, err := crypto.HashPassword(p.Password)
	if err != nil {
		return nil, err
	}

	var referrerID *uuid.UUID
	var referredVia *string
	if s.ReferralEnabled && p.ReferralCodeRef != "" {
		ref, err := s.Store.GetUserByReferralCode(ctx, strings.ToLower(strings.TrimSpace(p.ReferralCodeRef)))
		if err != nil {
			return nil, err
		}
		if ref != nil && ref.ID != uuid.Nil && ref.Email != email && ref.Status == "active" {
			rid := ref.ID
			referrerID = &rid
			refCode := p.ReferralCodeRef
			referredVia = &refCode
		}
	}

	refCode, err := generateReferralCode(p.Name)
	if err != nil {
		return nil, err
	}

	var name *string
	if p.Name != "" {
		n := p.Name
		name = &n
	}
	hp := hash

	u, err := s.Store.CreateUser(ctx, store.CreateUserParams{
		Email:           email,
		PasswordHash:    &hp,
		Name:            name,
		ReferralCode:    refCode,
		ReferredBy:      referrerID,
		ReferredViaCode: referredVia,
		EmailVerified:   false,
	})
	if err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return nil, ErrEmailTaken
		}
		return nil, err
	}

	if err := s.Store.EnsureWalletForUser(ctx, u.ID); err != nil {
		return nil, err
	}

	// Email verification token.
	token, err := crypto.RandomToken(32)
	if err != nil {
		return nil, err
	}
	_ = token // returned via email side-channel (SMTP wired later)
	if err := s.Store.CreateVerificationToken(ctx,
		u.ID, crypto.SHA256String(token), s.NowFn().Add(48*time.Hour),
	); err != nil {
		return nil, err
	}

	return &RegisterResult{User: u, NeedsEmailCode: true}, nil
}

// LoginParams ...
type LoginParams struct {
	Email     string
	Password  string
	UserAgent string
	IP        *netip.Addr
}

// Login verifies credentials and creates a session. Returns the opaque token (not the hash).
func (s *Service) Login(ctx context.Context, p LoginParams) (string, *store.User, error) {
	u, err := s.Store.GetUserByEmail(ctx, normalizeEmail(p.Email))
	if err != nil {
		return "", nil, err
	}
	if u == nil || u.PasswordHash == nil {
		return "", nil, ErrInvalidCredentials
	}
	if u.Status != "active" {
		return "", nil, ErrUserSuspended
	}
	if !crypto.VerifyPassword(*u.PasswordHash, p.Password) {
		return "", nil, ErrInvalidCredentials
	}
	tok, _, err := s.createSession(ctx, u.ID, p.UserAgent, p.IP)
	if err != nil {
		return "", nil, err
	}
	return tok, u, nil
}

// Logout deletes a session given the opaque token.
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.Store.DeleteSession(ctx, crypto.SHA256String(token))
}

// SessionUser returns the user associated with the session token, or nil.
func (s *Service) SessionUser(ctx context.Context, token string) (*store.User, error) {
	if token == "" {
		return nil, nil
	}
	sess, err := s.Store.GetSessionByTokenHash(ctx, crypto.SHA256String(token))
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, nil
	}
	return s.Store.GetUserByID(ctx, sess.UserID)
}

// EnsureUserForOAuth links a Google identity to a user, creating one if needed.
// Used by the OAuth callback handler.
type OAuthUserParams struct {
	Provider        string
	ProviderUID     string
	Email           string
	Name            string
	ReferralCodeRef string
	UserAgent       string
	IP              *netip.Addr
}

// EnsureUserForOAuth returns the user (creating + linking if necessary).
func (s *Service) EnsureUserForOAuth(ctx context.Context, p OAuthUserParams) (*store.User, error) {
	// 1. existing oauth link?
	if acc, err := s.Store.GetOAuth(ctx, p.Provider, p.ProviderUID); err != nil {
		return nil, err
	} else if acc != nil {
		return s.Store.GetUserByID(ctx, acc.UserID)
	}

	email := normalizeEmail(p.Email)
	// 2. existing email?
	if u, err := s.Store.GetUserByEmail(ctx, email); err != nil {
		return nil, err
	} else if u != nil {
		// link
		if err := s.Store.LinkOAuth(ctx, store.LinkOAuthParams{
			UserID: u.ID, Provider: p.Provider, ProviderUID: p.ProviderUID, Email: &email,
		}); err != nil {
			return nil, err
		}
		// auto-verify email since Google verified it
		if !u.EmailVerified {
			_ = s.Store.MarkEmailVerified(ctx, u.ID)
		}
		return u, nil
	}

	// 3. create user
	var referrerID *uuid.UUID
	var referredVia *string
	if s.ReferralEnabled && p.ReferralCodeRef != "" {
		ref, _ := s.Store.GetUserByReferralCode(ctx, strings.ToLower(strings.TrimSpace(p.ReferralCodeRef)))
		if ref != nil && ref.Status == "active" && ref.Email != email {
			rid := ref.ID
			referrerID = &rid
			rc := p.ReferralCodeRef
			referredVia = &rc
		}
	}
	refCode, err := generateReferralCode(p.Name)
	if err != nil {
		return nil, err
	}
	var nm *string
	if p.Name != "" {
		x := p.Name
		nm = &x
	}
	u, err := s.Store.CreateUser(ctx, store.CreateUserParams{
		Email:           email,
		PasswordHash:    nil,
		Name:            nm,
		ReferralCode:    refCode,
		ReferredBy:      referrerID,
		ReferredViaCode: referredVia,
		EmailVerified:   true, // Google verified
	})
	if err != nil {
		return nil, err
	}
	if err := s.Store.EnsureWalletForUser(ctx, u.ID); err != nil {
		return nil, err
	}
	if err := s.Store.LinkOAuth(ctx, store.LinkOAuthParams{
		UserID: u.ID, Provider: p.Provider, ProviderUID: p.ProviderUID, Email: &email,
	}); err != nil {
		return nil, err
	}
	return u, nil
}

// IssueSession is exposed for OAuth callback (already authenticated via Google).
func (s *Service) IssueSession(ctx context.Context, userID uuid.UUID, ua string, ip *netip.Addr) (string, error) {
	tok, _, err := s.createSession(ctx, userID, ua, ip)
	return tok, err
}

func (s *Service) createSession(ctx context.Context, userID uuid.UUID, ua string, ip *netip.Addr) (string, *store.Session, error) {
	tok, err := crypto.RandomToken(32)
	if err != nil {
		return "", nil, err
	}
	var uaPtr *string
	if ua != "" {
		uaPtr = &ua
	}
	sess, err := s.Store.CreateSession(ctx, store.CreateSessionParams{
		UserID:    userID,
		TokenHash: crypto.SHA256String(tok),
		UserAgent: uaPtr,
		IP:        ip,
		ExpiresAt: s.NowFn().Add(s.SessionTTL),
	})
	if err != nil {
		return "", nil, err
	}
	return tok, sess, nil
}

// ----- helpers -----

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// generateReferralCode returns a stable, lowercase, URL-safe code like `budi-x4z9`.
func generateReferralCode(name string) (string, error) {
	base := slugify(name)
	if base == "" {
		base = "user"
	}
	suffix, err := randAlpha(4)
	if err != nil {
		return "", err
	}
	return base + "-" + suffix, nil
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteByte('-')
		}
		if b.Len() >= 16 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

func randAlpha(n int) (string, error) {
	const alpha = "abcdefghijklmnopqrstuvwxyz0123456789"
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	for i, b := range buf {
		buf[i] = alpha[int(b)%len(alpha)]
	}
	return string(buf), nil
}
