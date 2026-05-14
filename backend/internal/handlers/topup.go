package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/ai-gateway/backend/internal/auth"
	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/paymenku"
	"github.com/ai-gateway/backend/internal/promo"
	"github.com/ai-gateway/backend/internal/store"
	"github.com/ai-gateway/backend/internal/topup"
)

// TopupHandlers ...
type TopupHandlers struct {
	Svc       *topup.Service
	Paymenku  *paymenku.Client
	Promo     *promo.Service
	Store     *store.Store
	ReturnURL string
}

// Channels proxies paymenku /payment-channels.
func (h *TopupHandlers) Channels(w http.ResponseWriter, r *http.Request) {
	ch, err := h.Paymenku.GetChannels(r.Context())
	if err != nil {
		httpx.WriteError(w, httpx.ErrUpstream(err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"channels": ch})
}

type createTopupReq struct {
	Amount      int64  `json:"amount"`
	ChannelCode string `json:"channel_code"`
	PromoCode   string `json:"promo_code,omitempty"`
}

// Create creates a topup and returns the pay_url + payment_info.
func (h *TopupHandlers) Create(w http.ResponseWriter, r *http.Request) {
	var req createTopupReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	u := auth.UserFrom(r.Context())
	name := ""
	if u.Name != nil {
		name = *u.Name
	}
	res, err := h.Svc.Create(r.Context(), topup.CreateRequest{
		UserID:      u.ID,
		UserEmail:   u.Email,
		UserName:    name,
		AmountIDR:   req.Amount,
		ChannelCode: strings.TrimSpace(req.ChannelCode),
		PromoCode:   req.PromoCode,
		ReturnURL:   h.ReturnURL,
	})
	if err != nil {
		switch {
		case errors.Is(err, topup.ErrAmountTooSmall),
			errors.Is(err, topup.ErrAmountTooLarge):
			httpx.WriteError(w, httpx.ErrValidation(err.Error()))
		default:
			httpx.WriteError(w, httpx.ErrBadRequest(err.Error()))
		}
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"id":               res.Topup.ID,
		"reference_id":     res.Topup.ReferenceID,
		"amount_idr":       res.Topup.AmountIDR,
		"bonus_amount_idr": res.BonusIDR,
		"pay_url":          res.PayURL,
		"status":           "pending",
	})
}

// Get returns one topup if owned by the user.
func (h *TopupHandlers) Get(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest("invalid id"))
		return
	}
	t, err := h.findOwned(r, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, topupOut(t))
}

// List ...
func (h *TopupHandlers) List(w http.ResponseWriter, r *http.Request) {
	uid := auth.UserIDFrom(r.Context())
	rows, err := h.Store.ListTopups(r.Context(), uid, 50)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		out = append(out, topupOut(&rows[i]))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"topups": out})
}

func (h *TopupHandlers) findOwned(r *http.Request, id uuid.UUID) (*store.Topup, error) {
	uid := auth.UserIDFrom(r.Context())
	rows, err := h.Store.ListTopups(r.Context(), uid, 200)
	if err != nil {
		return nil, httpx.ErrInternal(err.Error())
	}
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i], nil
		}
	}
	return nil, httpx.ErrNotFound("topup not found")
}

func topupOut(t *store.Topup) map[string]any {
	return map[string]any{
		"id":               t.ID,
		"reference_id":     t.ReferenceID,
		"trx_id":           t.TrxID,
		"amount_idr":       t.AmountIDR,
		"bonus_amount_idr": t.BonusAmountIDR,
		"channel_code":     t.ChannelCode,
		"status":           t.Status,
		"pay_url":          t.PayURL,
		"payment_info":     t.PaymentInfo,
		"expires_at":       t.ExpiresAt,
		"paid_at":          t.PaidAt,
		"created_at":       t.CreatedAt,
		"updated_at":       t.UpdatedAt,
	}
}
