package handlers

import (
	"net/http"

	"github.com/ai-gateway/backend/internal/auth"
	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/promo"
)

// PromoHandlers ...
type PromoHandlers struct {
	Svc *promo.Service
}

type validatePromoReq struct {
	Code   string `json:"code"`
	Amount int64  `json:"amount"`
}

// Validate previews a topup_bonus code without redeeming it.
// (signup_credit is checked at register time.)
func (h *PromoHandlers) Validate(w http.ResponseWriter, r *http.Request) {
	var req validatePromoReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	uid := auth.UserIDFrom(r.Context())
	calc, err := h.Svc.PreviewTopupBonus(r.Context(), req.Code, uid, req.Amount)
	if err != nil {
		httpx.WriteError(w, httpx.ErrValidation(err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"valid":            true,
		"code":             calc.Promo.Code,
		"kind":             calc.Promo.Kind,
		"value_mode":       calc.Promo.ValueMode,
		"value_num":        calc.Promo.ValueNum,
		"min_topup_idr":    calc.Promo.MinTopupIDR,
		"bonus_amount_idr": calc.BonusIDR,
	})
}
