// Package apikey handles generation, hashing, and validation of API keys.
package apikey

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/ai-gateway/backend/internal/crypto"
)

// Prefix used for live keys. We may add `sk_test_` later.
const Prefix = "sk_live_"

// New generates a fresh API key. Returns the full key (display once) and its
// short prefix used for UI listing.
func New() (full string, displayPrefix string, hash []byte, err error) {
	buf := make([]byte, 24)
	if _, err = rand.Read(buf); err != nil {
		return "", "", nil, err
	}
	body := base64.RawURLEncoding.EncodeToString(buf)
	full = Prefix + body
	displayPrefix = Prefix + body[:6] // sk_live_xxxxxx
	hash = crypto.SHA256String(full)
	return
}

// HashOf returns the canonical hash for a key string.
func HashOf(key string) []byte { return crypto.SHA256String(strings.TrimSpace(key)) }

// ParseAuthorization extracts the raw key from an Authorization or x-api-key header.
// Accepts:
//
//	Authorization: Bearer sk_live_xxx
//	x-api-key: sk_live_xxx
func ParseAuthorization(authHeader, xApiKeyHeader string) (string, error) {
	v := strings.TrimSpace(xApiKeyHeader)
	if v == "" {
		v = strings.TrimSpace(authHeader)
		const prefix = "Bearer "
		if !strings.HasPrefix(v, prefix) {
			return "", errors.New("missing bearer token")
		}
		v = strings.TrimPrefix(v, prefix)
	}
	v = strings.TrimSpace(v)
	if v == "" {
		return "", errors.New("missing api key")
	}
	if !strings.HasPrefix(v, Prefix) {
		return "", errors.New("invalid api key format")
	}
	return v, nil
}
