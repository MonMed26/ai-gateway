package handlers

import (
	"net/http"
	"strings"

	"github.com/ai-gateway/backend/internal/apikey"
	"github.com/ai-gateway/backend/internal/auth"
	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/store"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// APIKeyHandlers manages API keys.
type APIKeyHandlers struct {
	Store *store.Store
}

// List returns the user's keys (no secrets).
func (h *APIKeyHandlers) List(w http.ResponseWriter, r *http.Request) {
	uid := auth.UserIDFrom(r.Context())
	keys, err := h.Store.ListAPIKeys(r.Context(), uid)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	out := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, map[string]any{
			"id":           k.ID,
			"name":         k.Name,
			"prefix":       k.Prefix,
			"last_used_at": k.LastUsedAt,
			"revoked_at":   k.RevokedAt,
			"created_at":   k.CreatedAt,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"keys": out})
}

type createKeyReq struct {
	Name string `json:"name"`
}

// Create generates a key. The full secret is returned ONCE in this response.
func (h *APIKeyHandlers) Create(w http.ResponseWriter, r *http.Request) {
	var req createKeyReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		httpx.WriteError(w, httpx.ErrValidation("name is required"))
		return
	}
	uid := auth.UserIDFrom(r.Context())

	full, prefix, hash, err := apikey.New()
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	row, err := h.Store.CreateAPIKey(r.Context(), store.CreateAPIKeyParams{
		UserID: uid, Name: req.Name, Prefix: prefix, KeyHash: hash,
	})
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"id":         row.ID,
		"name":       row.Name,
		"prefix":     row.Prefix,
		"created_at": row.CreatedAt,
		// IMPORTANT: the only time `secret` is returned.
		"secret": full,
	})
}

// Revoke revokes a key (idempotent).
func (h *APIKeyHandlers) Revoke(w http.ResponseWriter, r *http.Request) {
	uid := auth.UserIDFrom(r.Context())
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest("invalid id"))
		return
	}
	if err := h.Store.RevokeAPIKey(r.Context(), uid, id); err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
