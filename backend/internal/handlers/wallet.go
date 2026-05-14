package handlers

import (
	"net/http"

	"github.com/ai-gateway/backend/internal/auth"
	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/store"
)

// WalletHandlers exposes wallet & ledger endpoints.
type WalletHandlers struct {
	Store *store.Store
}

// Get returns balance, bonus_balance, hold (in micro-IDR).
func (h *WalletHandlers) Get(w http.ResponseWriter, r *http.Request) {
	uid := auth.UserIDFrom(r.Context())
	wallet, err := h.Store.GetWallet(r.Context(), uid)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	if wallet == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"balance_micro":       0,
			"bonus_balance_micro": 0,
			"hold_micro":          0,
		})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"balance_micro":       wallet.Balance,
		"bonus_balance_micro": wallet.BonusBalance,
		"hold_micro":          wallet.Hold,
	})
}

// Ledger returns recent ledger entries.
func (h *WalletHandlers) Ledger(w http.ResponseWriter, r *http.Request) {
	uid := auth.UserIDFrom(r.Context())
	entries, err := h.Store.ListLedger(r.Context(), uid, 100)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		out = append(out, map[string]any{
			"id":                  e.ID,
			"kind":                e.Kind,
			"bucket":              e.Bucket,
			"amount_micro":        e.Amount,
			"balance_after":       e.BalanceAfter,
			"bonus_balance_after": e.BonusBalanceAfter,
			"ref_type":            e.RefType,
			"ref_id":              e.RefID,
			"created_at":          e.CreatedAt,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"entries": out})
}
