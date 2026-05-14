package handlers

import (
	"net/http"
	"time"

	"github.com/ai-gateway/backend/internal/auth"
	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/store"
)

// UsageHandlers exposes usage rollup + per-request listing.
type UsageHandlers struct {
	Store *store.Store
}

// Rollup returns the user's stats over the last 30 days.
func (h *UsageHandlers) Rollup(w http.ResponseWriter, r *http.Request) {
	uid := auth.UserIDFrom(r.Context())
	since := time.Now().Add(-30 * 24 * time.Hour)
	rl, err := h.Store.GetUsageRollup(r.Context(), uid, since)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"req_count":  rl.ReqCount,
		"in_tokens":  rl.InTokens,
		"out_tokens": rl.OutTokens,
		"cost_micro": rl.CostMicro,
	})
}

// Logs returns the latest 50 logs.
func (h *UsageHandlers) Logs(w http.ResponseWriter, r *http.Request) {
	uid := auth.UserIDFrom(r.Context())
	rows, err := h.Store.ListUsageLogs(r.Context(), uid, 50)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, l := range rows {
		out = append(out, map[string]any{
			"id":              l.ID,
			"request_id":      l.RequestID,
			"endpoint":        l.Endpoint,
			"model":           l.ModelDisplayID,
			"provider":        l.ProviderCode,
			"prompt_tokens":   l.PromptTokens,
			"completion_tokens": l.CompletionTokens,
			"total_tokens":    l.TotalTokens,
			"cost_user_idr":   l.CostUserIDR,
			"status_code":     l.StatusCode,
			"duration_ms":     l.DurationMs,
			"is_stream":       l.IsStream,
			"created_at":      l.CreatedAt,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"logs": out})
}

// Models exposes the public catalogue used by the dashboard.
type ModelsHandlers struct {
	Store *store.Store
}

// List ...
func (h *ModelsHandlers) List(w http.ResponseWriter, r *http.Request) {
	models, err := h.Store.ListModels(r.Context())
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	out := make([]map[string]any, 0, len(models))
	for _, m := range models {
		out = append(out, map[string]any{
			"display_id":           m.DisplayID,
			"provider":             m.ProviderCode,
			"family":               m.Family,
			"context_window":       m.ContextWindow,
			"price_in_usd_per_1m":  m.PriceInUSDPer1M,
			"price_out_usd_per_1m": m.PriceOutUSDPer1M,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"models": out})
}
