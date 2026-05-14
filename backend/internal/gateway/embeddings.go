package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/middleware"
	"github.com/ai-gateway/backend/internal/pricing"
	"github.com/ai-gateway/backend/internal/store"
)

type embeddingsRequest struct {
	Model string `json:"model"`
	Input any    `json:"input"`
}

// HandleEmbeddings forwards OpenAI-compat /v1/embeddings.
//
// We charge using the prompt token count from the response usage block.
func (e *Engine) HandleEmbeddings(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	lg := middleware.LoggerFrom(r.Context(), nil)
	ctx := r.Context()

	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest("read body"))
		return
	}
	var req embeddingsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest("invalid json"))
		return
	}
	if strings.TrimSpace(req.Model) == "" {
		httpx.WriteError(w, httpx.ErrValidation("missing model"))
		return
	}

	model, err := e.Store.FindModelForDisplayID(ctx, req.Model)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	if model == nil {
		httpx.WriteError(w, httpx.ErrNotFound(fmt.Sprintf("model %q not enabled", req.Model)))
		return
	}

	cfg, err := e.Store.GetPricingConfig(ctx)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}

	// Estimate hold from input size.
	estIn := pricing.EstimatePromptTokens(stringifyInput(req.Input))
	estMicro, _ := pricing.CostMicroIDR(estIn, 0,
		model.PriceInUSDPer1M, 0, cfg.UsdToIDR, cfg.MarkupPercent)
	holdMicro := estMicro + estMicro/5
	if holdMicro <= 0 {
		holdMicro = 500_000
	}

	uid := UserIDFrom(ctx)
	keyID := APIKeyIDFrom(ctx)

	hold, err := e.Store.ReserveHold(ctx, uid, holdMicro)
	if err != nil {
		if errors.Is(err, store.ErrInsufficientFunds) {
			httpx.WriteError(w, httpx.ErrInsufficientBalance(""))
			return
		}
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}

	bodyOut := rewriteModel(body, model.UpstreamID)
	upstreamURL := strings.TrimRight(model.ProviderBaseURL, "/") + "/embeddings"
	upReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, upstreamURL, bytes.NewReader(bodyOut))
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("Accept", "application/json")
	if k, err := e.decryptKey(model.ProviderAPIKeyEnc); err == nil && k != "" {
		upReq.Header.Set("Authorization", "Bearer "+k)
	}

	resp, err := e.HTTP.Do(upReq)
	if err != nil {
		_ = e.Store.ReleaseHold(ctx, uid, hold)
		httpx.WriteError(w, httpx.ErrUpstream(err.Error()))
		return
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		_ = e.Store.ReleaseHold(ctx, uid, hold)
		httpx.WriteError(w, httpx.ErrUpstream("read upstream"))
		return
	}

	if resp.StatusCode >= 400 {
		_ = e.Store.ReleaseHold(ctx, uid, hold)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(respBody)
		return
	}

	var u usageResponse
	_ = json.Unmarshal(respBody, &u)
	var promptT, totalT int
	if u.Usage != nil {
		promptT = u.Usage.PromptTokens
		totalT = u.Usage.TotalTokens
	} else {
		promptT = estIn
		totalT = promptT
	}
	realMicro, costUSD := pricing.CostMicroIDR(promptT, 0,
		model.PriceInUSDPer1M, 0, cfg.UsdToIDR, cfg.MarkupPercent)

	if err := e.Store.ReconcileHold(ctx, store.ReconcileHoldParams{
		UserID:   uid,
		Hold:     hold,
		RealCost: realMicro,
		RefType:  "usage_log",
		RefID:    middleware.RequestIDFrom(ctx),
		Meta: map[string]any{
			"model":    model.DisplayID,
			"provider": model.ProviderCode,
			"endpoint": "openai.embeddings",
		},
	}); err != nil && lg != nil {
		lg.Error("reconcile embeddings", "error", err)
	}

	rid := middleware.RequestIDFrom(ctx)
	if rid == "" {
		rid = uuid.NewString()
	}
	_ = e.Store.InsertUsageLog(ctx, store.InsertUsageLogParams{
		UserID:          uid,
		APIKeyID:        &keyID,
		RequestID:       rid,
		Endpoint:        "openai.embeddings",
		ModelDisplayID:  model.DisplayID,
		ProviderCode:    model.ProviderCode,
		UpstreamModelID: model.UpstreamID,
		PromptTokens:    promptT,
		TotalTokens:     totalT,
		CostUpstreamUSD: costUSD,
		CostUserIDR:     realMicro,
		StatusCode:      resp.StatusCode,
		DurationMs:      int(time.Since(start).Milliseconds()),
	})

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Gateway-Provider", model.ProviderCode)
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBody)
}

func stringifyInput(in any) string {
	switch v := in.(type) {
	case string:
		return v
	case []any:
		var b strings.Builder
		for _, p := range v {
			if s, ok := p.(string); ok {
				b.WriteString(s)
				b.WriteByte('\n')
			}
		}
		return b.String()
	default:
		b, _ := json.Marshal(in)
		return string(b)
	}
}
