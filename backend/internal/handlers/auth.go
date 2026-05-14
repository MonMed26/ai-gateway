// Package handlers wires the HTTP endpoints onto domain services.
package handlers

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/ai-gateway/backend/internal/auth"
	"github.com/ai-gateway/backend/internal/config"
	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/promo"
	"github.com/ai-gateway/backend/internal/referral"
	"github.com/ai-gateway/backend/internal/store"
)

// AuthHandlers handles register/login/logout/oauth.
type AuthHandlers struct {
	Cfg          *config.Config
	Svc          *auth.Service
	Promo        *promo.Service
	Referral     *referral.Service
	Logger       *slog.Logger
	Google       *auth.GoogleClient
	Cookie       auth.CookieOptions
	DashboardURL string
}

// CookieFromConfig builds the cookie options from config.
func CookieFromConfig(c *config.Config) auth.CookieOptions {
	sameSite := http.SameSiteLaxMode
	return auth.CookieOptions{
		Name:     c.SessionCookieName,
		Domain:   c.SessionCookieDomain,
		Secure:   c.IsProduction(),
		SameSite: sameSite,
		Path:     "/",
		TTL:      time.Duration(c.SessionTTLHours) * time.Hour,
	}
}

// ----- /api/auth/register -----

type registerReq struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	Name      string `json:"name"`
	PromoCode string `json:"promo_code,omitempty"`
}

// Register handler.
func (h *AuthHandlers) Register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	req.Email = strings.TrimSpace(req.Email)
	req.Name = strings.TrimSpace(req.Name)
	if req.Email == "" || req.Password == "" {
		httpx.WriteError(w, httpx.ErrValidation("email and password are required"))
		return
	}
	if len(req.Password) < 8 {
		httpx.WriteError(w, httpx.ErrValidation("password must be at least 8 characters"))
		return
	}

	ip := remoteIP(r)
	res, err := h.Svc.Register(r.Context(), auth.RegisterParams{
		Email:           req.Email,
		Password:        req.Password,
		Name:            req.Name,
		ReferralCodeRef: readRefCookie(r),
		UserAgent:       r.UserAgent(),
		IP:              ip,
	})
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrEmailTaken):
			httpx.WriteError(w, httpx.ErrConflict("email already registered"))
		default:
			httpx.WriteError(w, httpx.ErrBadRequest(err.Error()))
		}
		return
	}

	// Apply signup_credit promo if provided. Failures here don't roll back the
	// user — we just don't credit. Validation errors are surfaced as a soft warning.
	var bonusIDR int64
	if h.Promo != nil && strings.TrimSpace(req.PromoCode) != "" {
		if applied, err := h.Promo.ApplySignupCredit(r.Context(), req.PromoCode, res.User.ID); err == nil {
			bonusIDR = applied
		}
	}

	// Referral signup hook (referee bonus + flat_on_signup if configured).
	if h.Referral != nil {
		h.Referral.OnSignup(r.Context(), h.Logger, res.User.ID)
	}

	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"user":             userPublic(res.User),
		"signup_bonus_idr": bonusIDR,
	})
}

// ----- /api/auth/login -----

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Login handler.
func (h *AuthHandlers) Login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	tok, u, err := h.Svc.Login(r.Context(), auth.LoginParams{
		Email:     req.Email,
		Password:  req.Password,
		UserAgent: r.UserAgent(),
		IP:        remoteIP(r),
	})
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidCredentials):
			httpx.WriteError(w, httpx.ErrUnauthorized("invalid email or password"))
		case errors.Is(err, auth.ErrUserSuspended):
			httpx.WriteError(w, httpx.ErrForbidden("account suspended"))
		default:
			httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		}
		return
	}
	auth.SetSessionCookie(w, h.Cookie, tok)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": userPublic(u)})
}

// ----- /api/auth/logout -----

// Logout handler.
func (h *AuthHandlers) Logout(w http.ResponseWriter, r *http.Request) {
	tok := auth.ReadSessionCookie(r, h.Cookie.Name)
	_ = h.Svc.Logout(r.Context(), tok)
	auth.ClearSessionCookie(w, h.Cookie)
	w.WriteHeader(http.StatusNoContent)
}

// ----- /api/me -----

// Me returns the current user.
func (h *AuthHandlers) Me(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if u == nil {
		httpx.WriteError(w, httpx.ErrUnauthorized(""))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": userPublic(u)})
}

// ----- /api/auth/google + /api/auth/google/callback -----

// GoogleStart redirects the user to Google's authorize URL.
func (h *AuthHandlers) GoogleStart(w http.ResponseWriter, r *http.Request) {
	if h.Google == nil || !h.Google.IsConfigured() {
		httpx.WriteError(w, httpx.ErrBadRequest("google oauth not configured"))
		return
	}
	payload := map[string]string{}
	if ref := readRefCookie(r); ref != "" {
		payload["ref"] = ref
	}
	url, err := h.Google.AuthorizeURL(r.Context(), payload, 10*time.Minute)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	http.Redirect(w, r, url, http.StatusFound)
}

// GoogleCallback exchanges the code, ensures a user, and issues a session cookie.
func (h *AuthHandlers) GoogleCallback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	if state == "" || code == "" {
		httpx.WriteError(w, httpx.ErrBadRequest("missing state or code"))
		return
	}
	prof, payload, err := h.Google.Exchange(r.Context(), state, code)
	if err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest(err.Error()))
		return
	}
	if !prof.EmailVerified {
		httpx.WriteError(w, httpx.ErrForbidden("google account email not verified"))
		return
	}
	u, err := h.Svc.EnsureUserForOAuth(r.Context(), auth.OAuthUserParams{
		Provider:        "google",
		ProviderUID:     prof.Sub,
		Email:           prof.Email,
		Name:            prof.Name,
		ReferralCodeRef: payload["ref"],
		UserAgent:       r.UserAgent(),
		IP:              remoteIP(r),
	})
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	if h.Referral != nil {
		h.Referral.OnSignup(r.Context(), h.Logger, u.ID)
	}
	tok, err := h.Svc.IssueSession(r.Context(), u.ID, r.UserAgent(), remoteIP(r))
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	auth.SetSessionCookie(w, h.Cookie, tok)
	dest, _ := url.JoinPath(h.DashboardURL, "/overview")
	http.Redirect(w, r, dest, http.StatusFound)
}

// ----- helpers -----

func userPublic(u *store.User) map[string]any {
	if u == nil {
		return nil
	}
	return map[string]any{
		"id":             u.ID,
		"email":          u.Email,
		"name":           u.Name,
		"role":           u.Role,
		"email_verified": u.EmailVerified,
		"status":         u.Status,
		"referral_code":  u.ReferralCode,
		"created_at":     u.CreatedAt,
	}
}

// readRefCookie pulls the ref_code cookie set by the frontend on landing.
func readRefCookie(r *http.Request) string {
	c, err := r.Cookie("ref_code")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(c.Value)
}

func remoteIP(r *http.Request) *netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if x := r.Header.Get("X-Forwarded-For"); x != "" {
		if i := strings.IndexByte(x, ','); i > 0 {
			x = x[:i]
		}
		host = strings.TrimSpace(x)
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return nil
	}
	return &a
}
