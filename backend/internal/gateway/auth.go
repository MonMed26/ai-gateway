// Package gateway forwards user requests to upstream LLM providers, enforcing
// API key auth, hold + reconcile billing, and logging usage.
package gateway

import (
	"context"
	"net/http"

	"github.com/ai-gateway/backend/internal/apikey"
	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/store"
	"github.com/google/uuid"
)

type ctxKey string

const (
	ctxKeyUserID ctxKey = "gw_user_id"
	ctxKeyKeyID  ctxKey = "gw_api_key_id"
)

// AuthMiddleware checks the Bearer token against api_keys.
func AuthMiddleware(st *store.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rawKey, err := apikey.ParseAuthorization(r.Header.Get("Authorization"), r.Header.Get("X-Api-Key"))
			if err != nil {
				httpx.WriteError(w, httpx.ErrUnauthorized("missing or invalid api key"))
				return
			}
			row, err := st.LookupAPIKeyByHash(r.Context(), apikey.HashOf(rawKey))
			if err != nil {
				httpx.WriteError(w, httpx.ErrInternal(err.Error()))
				return
			}
			if row == nil {
				httpx.WriteError(w, httpx.ErrUnauthorized("invalid api key"))
				return
			}
			// Best-effort touch.
			go func(id uuid.UUID) {
				_ = st.TouchAPIKey(context.Background(), id)
			}(row.ID)
			ctx := context.WithValue(r.Context(), ctxKeyUserID, row.UserID)
			ctx = context.WithValue(ctx, ctxKeyKeyID, row.ID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// UserIDFrom returns the API-key authenticated user id.
func UserIDFrom(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(ctxKeyUserID).(uuid.UUID)
	return v
}

// APIKeyIDFrom returns the API key id.
func APIKeyIDFrom(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(ctxKeyKeyID).(uuid.UUID)
	return v
}
