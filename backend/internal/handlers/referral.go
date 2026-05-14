package handlers

import (
	"net/http"

	"github.com/ai-gateway/backend/internal/auth"
	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/store"
)

// ReferralHandlers exposes user-facing referral data.
type ReferralHandlers struct {
	Store *store.Store
}

// Info returns the user's referral code, link, and stats.
func (h *ReferralHandlers) Info(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	cfg, _ := h.Store.GetReferralConfig(r.Context())
	stats, err := h.Store.GetReferralStats(r.Context(), u.ID)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	out := map[string]any{
		"referral_code":    u.ReferralCode,
		"referral_count":   stats.ReferralCount,
		"paid_events":      stats.PaidEvents,
		"reward_total_idr": stats.RewardTotal,
	}
	if cfg != nil {
		out["config"] = map[string]any{
			"enabled":                  cfg.Enabled,
			"reward_mode":              cfg.RewardMode,
			"reward_percent":           cfg.RewardPercent,
			"reward_flat_idr":          cfg.RewardFlatIDR,
			"min_qualifying_topup_idr": cfg.MinQualifyingTopupIDR,
			"referee_signup_bonus_idr": cfg.RefereeSignupBonusIDR,
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Events returns the user's recent referral reward events.
func (h *ReferralHandlers) Events(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	rows, err := h.Store.ListReferralEvents(r.Context(), u.ID, 50)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, e := range rows {
		out = append(out, map[string]any{
			"id":         e.ID,
			"referee_id": e.RefereeID,
			"event_kind": e.EventKind,
			"reward_idr": e.RewardIDR,
			"status":     e.Status,
			"created_at": e.CreatedAt,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"events": out})
}
