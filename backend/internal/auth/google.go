package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/oauth2"
	googleoauth "golang.org/x/oauth2/google"

	"github.com/ai-gateway/backend/internal/crypto"
)

// GoogleConfig holds the OAuth client info.
type GoogleConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

// GoogleClient wraps the OAuth2 helpers.
type GoogleClient struct {
	cfg   *oauth2.Config
	redis *redis.Client
}

// NewGoogle ...
func NewGoogle(c GoogleConfig, rdb *redis.Client) *GoogleClient {
	return &GoogleClient{
		cfg: &oauth2.Config{
			ClientID:     c.ClientID,
			ClientSecret: c.ClientSecret,
			RedirectURL:  c.RedirectURL,
			Scopes: []string{
				"https://www.googleapis.com/auth/userinfo.email",
				"https://www.googleapis.com/auth/userinfo.profile",
			},
			Endpoint: googleoauth.Endpoint,
		},
		redis: rdb,
	}
}

// IsConfigured reports whether Google OAuth credentials were provided.
func (g *GoogleClient) IsConfigured() bool {
	return g != nil && g.cfg != nil && g.cfg.ClientID != "" && g.cfg.ClientSecret != "" && g.cfg.RedirectURL != ""
}

// AuthorizeURL builds an authorize URL with a CSRF state stored in Redis.
// The optional `payload` map is round-tripped via Redis (e.g. to remember the
// referral code that came in via cookie at /api/auth/google).
func (g *GoogleClient) AuthorizeURL(ctx context.Context, payload map[string]string, ttl time.Duration) (string, error) {
	if !g.IsConfigured() {
		return "", errors.New("google oauth not configured")
	}
	state, err := crypto.RandomToken(24)
	if err != nil {
		return "", err
	}
	b, _ := json.Marshal(payload)
	if err := g.redis.Set(ctx, "oauth:google:"+state, string(b), ttl).Err(); err != nil {
		return "", err
	}
	return g.cfg.AuthCodeURL(state, oauth2.AccessTypeOnline), nil
}

// Exchange validates the state and returns the user profile and original payload.
type GoogleProfile struct {
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
}

// Exchange ...
func (g *GoogleClient) Exchange(ctx context.Context, state, code string) (*GoogleProfile, map[string]string, error) {
	if !g.IsConfigured() {
		return nil, nil, errors.New("google oauth not configured")
	}
	key := "oauth:google:" + state
	raw, err := g.redis.GetDel(ctx, key).Result()
	if err != nil {
		return nil, nil, fmt.Errorf("invalid state")
	}
	payload := map[string]string{}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &payload)
	}

	tok, err := g.cfg.Exchange(ctx, code)
	if err != nil {
		return nil, nil, fmt.Errorf("exchange: %w", err)
	}

	client := g.cfg.Client(ctx, tok)
	resp, err := client.Get("https://www.googleapis.com/oauth2/v3/userinfo")
	if err != nil {
		return nil, nil, fmt.Errorf("userinfo: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("userinfo status %d", resp.StatusCode)
	}
	var p GoogleProfile
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		return nil, nil, fmt.Errorf("decode userinfo: %w", err)
	}
	return &p, payload, nil
}
