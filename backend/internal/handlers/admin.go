package handlers

import (
	"net/http"
	"time"

	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/store"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// AdminHandlers groups admin endpoints together.
type AdminHandlers struct {
	Store *store.Store
}

// ----- Pricing -----

type pricingPatchReq struct {
	MarkupPercent *float64 `json:"markup_percent,omitempty"`
	UsdToIDR      *float64 `json:"usd_to_idr,omitempty"`
	MinTopupIDR   *int64   `json:"min_topup_idr,omitempty"`
	MaxTopupIDR   *int64   `json:"max_topup_idr,omitempty"`
}

// PricingGet ...
func (a *AdminHandlers) PricingGet(w http.ResponseWriter, r *http.Request) {
	cfg, err := a.Store.GetPricingConfig(r.Context())
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cfg)
}

// PricingPatch ...
func (a *AdminHandlers) PricingPatch(w http.ResponseWriter, r *http.Request) {
	var req pricingPatchReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	cfg, err := a.Store.GetPricingConfig(r.Context())
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	if req.MarkupPercent != nil {
		cfg.MarkupPercent = *req.MarkupPercent
	}
	if req.UsdToIDR != nil {
		cfg.UsdToIDR = *req.UsdToIDR
	}
	if req.MinTopupIDR != nil {
		cfg.MinTopupIDR = *req.MinTopupIDR
	}
	if req.MaxTopupIDR != nil {
		cfg.MaxTopupIDR = *req.MaxTopupIDR
	}
	if _, err := a.Store.DB.Exec(r.Context(), `
		UPDATE pricing_config SET
		  markup_percent = $1, usd_to_idr = $2, min_topup_idr = $3, max_topup_idr = $4, updated_at = now()
		WHERE id = 1
	`, cfg.MarkupPercent, cfg.UsdToIDR, cfg.MinTopupIDR, cfg.MaxTopupIDR); err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cfg)
}

// ----- Referral config + events -----

type referralPatchReq struct {
	Enabled                *bool    `json:"enabled,omitempty"`
	RewardMode             *string  `json:"reward_mode,omitempty"`
	RewardPercent          *float64 `json:"reward_percent,omitempty"`
	RewardFlatIDR          *int64   `json:"reward_flat_idr,omitempty"`
	MinQualifyingTopupIDR  *int64   `json:"min_qualifying_topup_idr,omitempty"`
	MaxRewardPerEventIDR   *int64   `json:"max_reward_per_event_idr,omitempty"`
	MaxRewardPerRefereeIDR *int64   `json:"max_reward_per_referee_idr,omitempty"`
	RefereeSignupBonusIDR  *int64   `json:"referee_signup_bonus_idr,omitempty"`
}

// ReferralGet ...
func (a *AdminHandlers) ReferralGet(w http.ResponseWriter, r *http.Request) {
	cfg, err := a.Store.GetReferralConfig(r.Context())
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cfg)
}

// ReferralPatch ...
func (a *AdminHandlers) ReferralPatch(w http.ResponseWriter, r *http.Request) {
	var req referralPatchReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	cfg, err := a.Store.GetReferralConfig(r.Context())
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	if cfg == nil {
		cfg = &store.ReferralConfig{Enabled: true, RewardMode: "first_topup_percent"}
	}
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
	if req.RewardMode != nil {
		cfg.RewardMode = *req.RewardMode
	}
	if req.RewardPercent != nil {
		cfg.RewardPercent = *req.RewardPercent
	}
	if req.RewardFlatIDR != nil {
		cfg.RewardFlatIDR = *req.RewardFlatIDR
	}
	if req.MinQualifyingTopupIDR != nil {
		cfg.MinQualifyingTopupIDR = *req.MinQualifyingTopupIDR
	}
	if req.MaxRewardPerEventIDR != nil {
		cfg.MaxRewardPerEventIDR = req.MaxRewardPerEventIDR
	}
	if req.MaxRewardPerRefereeIDR != nil {
		cfg.MaxRewardPerRefereeIDR = req.MaxRewardPerRefereeIDR
	}
	if req.RefereeSignupBonusIDR != nil {
		cfg.RefereeSignupBonusIDR = *req.RefereeSignupBonusIDR
	}
	if err := a.Store.UpdateReferralConfig(r.Context(), cfg); err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cfg)
}

// ReferralEvents lists all events (admin view).
func (a *AdminHandlers) ReferralEvents(w http.ResponseWriter, r *http.Request) {
	rows, err := a.Store.DB.Query(r.Context(), `
		SELECT id, referrer_id, referee_id, event_kind, source_ref, reward_idr, status, created_at
		  FROM referral_events ORDER BY created_at DESC LIMIT 100
	`)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var e store.ReferralEvent
		if err := rows.Scan(
			&e.ID, &e.ReferrerID, &e.RefereeID, &e.EventKind, &e.SourceRef, &e.RewardIDR, &e.Status, &e.CreatedAt,
		); err != nil {
			httpx.WriteError(w, httpx.ErrInternal(err.Error()))
			return
		}
		out = append(out, map[string]any{
			"id":          e.ID,
			"referrer_id": e.ReferrerID,
			"referee_id":  e.RefereeID,
			"event_kind":  e.EventKind,
			"reward_idr":  e.RewardIDR,
			"status":      e.Status,
			"created_at":  e.CreatedAt,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"events": out})
}

// ReferralRevert reverts a previously paid event.
func (a *AdminHandlers) ReferralRevert(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest("invalid id"))
		return
	}
	if err := a.Store.RevertReferralEvent(r.Context(), id); err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest(err.Error()))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ----- Promo codes (admin CRUD) -----

type createPromoReq struct {
	Code           string   `json:"code"`
	Kind           string   `json:"kind"`            // 'topup_bonus' | 'signup_credit'
	ValueMode      string   `json:"value_mode"`      // 'percent' | 'flat'
	ValueNum       float64  `json:"value_num"`
	MinTopupIDR    int64    `json:"min_topup_idr"`
	MaxBonusIDR    *int64   `json:"max_bonus_idr,omitempty"`
	MaxRedemptions *int     `json:"max_redemptions,omitempty"`
	MaxPerUser     int      `json:"max_per_user"`
	StartsAt       *string  `json:"starts_at,omitempty"`
	EndsAt         *string  `json:"ends_at,omitempty"`
	Enabled        bool     `json:"enabled"`
}

// PromoList ...
func (a *AdminHandlers) PromoList(w http.ResponseWriter, r *http.Request) {
	rows, err := a.Store.DB.Query(r.Context(), `
		SELECT id, code, kind, value_mode, value_num, min_topup_idr, max_bonus_idr,
		       max_redemptions, max_per_user, redemptions, starts_at, ends_at,
		       enabled, created_by, created_at
		  FROM promo_codes ORDER BY created_at DESC
	`)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var p store.PromoCode
		if err := rows.Scan(
			&p.ID, &p.Code, &p.Kind, &p.ValueMode, &p.ValueNum, &p.MinTopupIDR, &p.MaxBonusIDR,
			&p.MaxRedemptions, &p.MaxPerUser, &p.Redemptions, &p.StartsAt, &p.EndsAt,
			&p.Enabled, &p.CreatedBy, &p.CreatedAt,
		); err != nil {
			httpx.WriteError(w, httpx.ErrInternal(err.Error()))
			return
		}
		out = append(out, map[string]any{
			"id":              p.ID,
			"code":            p.Code,
			"kind":            p.Kind,
			"value_mode":      p.ValueMode,
			"value_num":       p.ValueNum,
			"min_topup_idr":   p.MinTopupIDR,
			"max_bonus_idr":   p.MaxBonusIDR,
			"max_redemptions": p.MaxRedemptions,
			"max_per_user":    p.MaxPerUser,
			"redemptions":     p.Redemptions,
			"starts_at":       p.StartsAt,
			"ends_at":         p.EndsAt,
			"enabled":         p.Enabled,
			"created_at":      p.CreatedAt,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"codes": out})
}

// PromoCreate ...
func (a *AdminHandlers) PromoCreate(w http.ResponseWriter, r *http.Request) {
	var req createPromoReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if req.Code == "" || req.Kind == "" || req.ValueMode == "" {
		httpx.WriteError(w, httpx.ErrValidation("code, kind, value_mode required"))
		return
	}
	if req.MaxPerUser <= 0 {
		req.MaxPerUser = 1
	}
	var startsAt, endsAt *time.Time
	if req.StartsAt != nil && *req.StartsAt != "" {
		if t, err := time.Parse(time.RFC3339, *req.StartsAt); err == nil {
			startsAt = &t
		}
	}
	if req.EndsAt != nil && *req.EndsAt != "" {
		if t, err := time.Parse(time.RFC3339, *req.EndsAt); err == nil {
			endsAt = &t
		}
	}
	var id uuid.UUID
	if err := a.Store.DB.QueryRow(r.Context(), `
		INSERT INTO promo_codes
		  (code, kind, value_mode, value_num, min_topup_idr, max_bonus_idr,
		   max_redemptions, max_per_user, starts_at, ends_at, enabled)
		VALUES (LOWER($1), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id
	`,
		req.Code, req.Kind, req.ValueMode, req.ValueNum, req.MinTopupIDR, req.MaxBonusIDR,
		req.MaxRedemptions, req.MaxPerUser, startsAt, endsAt, req.Enabled,
	).Scan(&id); err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest(err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"id": id})
}

// ----- Stats -----

// Stats ...
func (a *AdminHandlers) Stats(w http.ResponseWriter, r *http.Request) {
	row := a.Store.DB.QueryRow(r.Context(), `
		SELECT
		  (SELECT count(*) FROM users WHERE status = 'active'),
		  (SELECT COALESCE(sum(amount_idr), 0) FROM topups WHERE status = 'paid'),
		  (SELECT COALESCE(sum(cost_user_idr), 0) FROM usage_logs),
		  (SELECT count(*) FROM usage_logs WHERE created_at > now() - interval '24 hours'),
		  (SELECT COALESCE(sum(reward_idr), 0) FROM referral_events WHERE status = 'paid')
	`)
	var users int
	var topupTotal, usageMicro, refReward int64
	var requests24h int64
	if err := row.Scan(&users, &topupTotal, &usageMicro, &requests24h, &refReward); err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"active_users":       users,
		"topup_total_idr":    topupTotal,
		"usage_total_micro":  usageMicro,
		"requests_24h":       requests24h,
		"referral_total_idr": refReward,
	})
}

// Users (lite) ...
func (a *AdminHandlers) Users(w http.ResponseWriter, r *http.Request) {
	rows, err := a.Store.DB.Query(r.Context(), `
		SELECT u.id, u.email, u.name, u.role, u.status, u.email_verified,
		       u.created_at, u.referral_code, u.referred_by,
		       COALESCE(w.balance, 0), COALESCE(w.bonus_balance, 0)
		  FROM users u
		  LEFT JOIN wallets w ON w.user_id = u.id
		 ORDER BY u.created_at DESC
		 LIMIT 200
	`)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var (
			id, refBy                      *uuid.UUID
			email, name, role, status, ref *string
			verified                       bool
			created                        time.Time
			balance, bonus                 int64
			emailV                         string
		)
		if err := rows.Scan(
			&id, &emailV, &name, &role, &status, &verified, &created, &ref, &refBy, &balance, &bonus,
		); err != nil {
			httpx.WriteError(w, httpx.ErrInternal(err.Error()))
			return
		}
		_ = email
		out = append(out, map[string]any{
			"id":                  id,
			"email":               emailV,
			"name":                name,
			"role":                role,
			"status":              status,
			"email_verified":      verified,
			"created_at":          created,
			"referral_code":       ref,
			"referred_by":         refBy,
			"balance_micro":       balance,
			"bonus_balance_micro": bonus,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"users": out})
}
