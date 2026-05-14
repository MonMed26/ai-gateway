package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/store"
	"github.com/google/uuid"
)

// CookieOptions controls how the session cookie is written.
type CookieOptions struct {
	Name     string
	Domain   string
	Secure   bool
	SameSite http.SameSite
	Path     string
	TTL      time.Duration
}

// SetSessionCookie writes the session cookie.
func SetSessionCookie(w http.ResponseWriter, opts CookieOptions, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     opts.Name,
		Value:    token,
		Path:     pathOr(opts.Path, "/"),
		Domain:   opts.Domain,
		Secure:   opts.Secure,
		HttpOnly: true,
		SameSite: opts.SameSite,
		Expires:  time.Now().Add(opts.TTL),
		MaxAge:   int(opts.TTL.Seconds()),
	})
}

// ClearSessionCookie ...
func ClearSessionCookie(w http.ResponseWriter, opts CookieOptions) {
	http.SetCookie(w, &http.Cookie{
		Name:     opts.Name,
		Value:    "",
		Path:     pathOr(opts.Path, "/"),
		Domain:   opts.Domain,
		Secure:   opts.Secure,
		HttpOnly: true,
		SameSite: opts.SameSite,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
}

func pathOr(p, def string) string {
	if p == "" {
		return def
	}
	return p
}

// ReadSessionCookie returns the session token or "".
func ReadSessionCookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

// ----- context helpers -----

type ctxKey string

const ctxKeyUser ctxKey = "user"

// WithUser injects the authenticated user into context.
func WithUser(ctx context.Context, u *store.User) context.Context {
	return context.WithValue(ctx, ctxKeyUser, u)
}

// UserFrom returns the current user, or nil.
func UserFrom(ctx context.Context) *store.User {
	if v, ok := ctx.Value(ctxKeyUser).(*store.User); ok {
		return v
	}
	return nil
}

// UserIDFrom returns the current user id or zero UUID.
func UserIDFrom(ctx context.Context) uuid.UUID {
	if u := UserFrom(ctx); u != nil {
		return u.ID
	}
	return uuid.Nil
}

// ----- middleware -----

// RequireSession enforces a valid session cookie. On failure, returns 401.
func RequireSession(svc *Service, cookieName string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tok := ReadSessionCookie(r, cookieName)
			if tok == "" {
				httpx.WriteError(w, httpx.ErrUnauthorized(""))
				return
			}
			u, err := svc.SessionUser(r.Context(), tok)
			if err != nil {
				httpx.WriteError(w, httpx.ErrInternal(err.Error()))
				return
			}
			if u == nil {
				httpx.WriteError(w, httpx.ErrUnauthorized("session expired"))
				return
			}
			if u.Status != "active" {
				httpx.WriteError(w, httpx.ErrForbidden("user suspended"))
				return
			}
			ctx := WithUser(r.Context(), u)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireAdmin enforces role=admin in addition to a session.
func RequireAdmin(svc *Service, cookieName string) func(http.Handler) http.Handler {
	require := RequireSession(svc, cookieName)
	return func(next http.Handler) http.Handler {
		return require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := UserFrom(r.Context())
			if u == nil || u.Role != "admin" {
				httpx.WriteError(w, httpx.ErrForbidden("admin required"))
				return
			}
			next.ServeHTTP(w, r)
		}))
	}
}
