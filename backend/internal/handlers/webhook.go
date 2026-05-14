package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/middleware"
	"github.com/ai-gateway/backend/internal/paymenku"
	"github.com/ai-gateway/backend/internal/store"
	"github.com/ai-gateway/backend/internal/topup"
)

// WebhookHandlers receives signed callbacks from Paymenku.
type WebhookHandlers struct {
	Svc           *topup.Service
	Store         *store.Store
	WebhookSecret string
}

// PaymenkuPayload represents the webhook body shape we care about.
type PaymenkuPayload struct {
	Event   string `json:"event"`
	TrxID   string `json:"trx_id"`
	RefID   string `json:"reference_id"`
	Status  string `json:"status"`
	Amount  string `json:"amount"`
	Channel string `json:"payment_channel"`
}

// Paymenku is the HTTP handler for POST /webhooks/paymenku.
//
// We must respond < 15s. We always record the event for audit + dedupe
// regardless of signature outcome.
func (h *WebhookHandlers) Paymenku(w http.ResponseWriter, r *http.Request) {
	lg := middleware.LoggerFrom(r.Context(), nil)

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest("read body"))
		return
	}

	sig := r.Header.Get("X-PaymenKu-Signature")
	ts := r.Header.Get("X-PaymenKu-Timestamp")
	verifyErr := paymenku.VerifySignature(h.WebhookSecret, ts, body, sig, 5*time.Minute)

	var p PaymenkuPayload
	if jsonErr := json.Unmarshal(body, &p); jsonErr != nil {
		// Still record the event for audit, then bail.
		_, _ = h.Store.RecordWebhookEvent(r.Context(), store.RecordWebhookEventParams{
			Source:      "paymenku",
			EventType:   "unknown",
			SignatureOK: verifyErr == nil,
			Payload:     body,
		})
		httpx.WriteError(w, httpx.ErrBadRequest("invalid payload"))
		return
	}

	id, err := h.Store.RecordWebhookEvent(r.Context(), store.RecordWebhookEventParams{
		Source:      "paymenku",
		EventType:   p.Event,
		SignatureOK: verifyErr == nil,
		Payload:     body,
		TrxID:       p.TrxID,
	})
	if err != nil && lg != nil {
		lg.Error("record webhook event", "error", err)
	}

	if verifyErr != nil {
		httpx.WriteError(w, httpx.ErrUnauthorized("invalid signature"))
		return
	}

	if p.Event == "payment.status_updated" && p.Status == "paid" && p.TrxID != "" {
		if err := h.Svc.HandlePaid(r.Context(), p.TrxID, body); err != nil {
			if lg != nil {
				lg.Error("handle paid", "trx_id", p.TrxID, "error", err)
			}
			httpx.WriteError(w, httpx.ErrInternal("processing failed"))
			return
		}
	}

	if id > 0 {
		_ = h.Store.MarkWebhookProcessed(r.Context(), id)
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ok":true}`))
}
