package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ai-gateway/backend/internal/crypto"
	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/middleware"
	"github.com/ai-gateway/backend/internal/pricing"
	"github.com/ai-gateway/backend/internal/store"
)

// Engine performs the non-streaming chat completions flow: auth, model lookup,
// hold, upstream call, reconcile, log.
type Engine struct {
	Store     *store.Store
	HTTP      *http.Client
	MasterKey []byte
}

// NewEngine constructs an engine using a shared HTTP client.
func NewEngine(st *store.Store, masterKey []byte) *Engine {
	return &Engine{
		Store:     st,
		MasterKey: masterKey,
		HTTP:      &http.Client{Timeout: 5 * time.Minute},
	}
}

// chatCompletionsRequest is just enough of the OpenAI shape to extract model
// and estimate token usage. We forward the original raw body untouched.
type chatCompletionsRequest struct {
	Model     string                   `json:"model"`
	Messages  []map[string]any         `json:"messages"`
	MaxTokens *int                     `json:"max_tokens,omitempty"`
	Stream    bool                     `json:"stream,omitempty"`
	StreamOpts map[string]any          `json:"stream_options,omitempty"`
}

type usageResponse struct {
	Usage *struct {
		PromptTokens     int     `json:"prompt_tokens"`
		CompletionTokens int     `json:"completion_tokens"`
		TotalTokens      int     `json:"total_tokens"`
		Cost             float64 `json:"cost,omitempty"` // some providers return this
	} `json:"usage,omitempty"`
}

// HandleChatCompletions handles POST /v1/chat/completions (non-streaming).
//
// The implementation is intentionally simple here in M4 — a streaming path will
// be added in M5 alongside an SSE harvester. For now, if `stream=true` we reply
// 501 to avoid charging without final usage.
func (e *Engine) HandleChatCompletions(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	lg := middleware.LoggerFrom(r.Context(), nil)
	ctx := r.Context()

	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest("read body"))
		return
	}

	var req chatCompletionsRequest
	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest("invalid json"))
		return
	}
	if req.Stream {
		// Re-dispatch to the streaming handler. We already consumed the body,
		// so reset r.Body before delegating.
		r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		e.HandleChatCompletionsStream(w, r)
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

	// Estimate hold: rough prompt token count + output cap (req.max_tokens or 1024).
	promptText := concatMessages(req.Messages)
	estIn := pricing.EstimatePromptTokens(promptText)
	estOut := 1024
	if req.MaxTokens != nil && *req.MaxTokens > 0 {
		estOut = *req.MaxTokens
	}
	estMicro, _ := pricing.CostMicroIDR(estIn, estOut,
		model.PriceInUSDPer1M, model.PriceOutUSDPer1M, cfg.UsdToIDR, cfg.MarkupPercent)
	holdMicro := estMicro + estMicro/5 // +20% safety
	if holdMicro <= 0 {
		holdMicro = 1_000_000 // 1 IDR floor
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

	// Forward upstream. On any failure here, release hold.
	upstreamURL := strings.TrimRight(model.ProviderBaseURL, "/") + "/chat/completions"
	upReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, upstreamURL, bytes.NewReader(rewriteModel(bodyBytes, model.UpstreamID)))
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("Accept", "application/json")
	if apiKey, err := e.decryptKey(model.ProviderAPIKeyEnc); err == nil && apiKey != "" {
		upReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := e.HTTP.Do(upReq)
	if err != nil {
		_ = e.Store.ReleaseHold(ctx, uid, hold)
		_ = e.logFailure(ctx, &model.DisplayID, model, uid, &keyID, "openai.chat", 0, err.Error(), int(time.Since(start).Milliseconds()), false, r)
		httpx.WriteError(w, httpx.ErrUpstream(err.Error()))
		return
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		_ = e.Store.ReleaseHold(ctx, uid, hold)
		httpx.WriteError(w, httpx.ErrUpstream("read upstream body: "+err.Error()))
		return
	}

	if resp.StatusCode >= 400 {
		_ = e.Store.ReleaseHold(ctx, uid, hold)
		_ = e.logFailure(ctx, &model.DisplayID, model, uid, &keyID, "openai.chat", resp.StatusCode, string(respBody), int(time.Since(start).Milliseconds()), false, r)
		// Pass through upstream JSON if it parses; else wrap.
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(respBody)
		return
	}

	// Parse usage to compute real cost.
	var usage usageResponse
	_ = json.Unmarshal(respBody, &usage)
	var promptT, complT, totalT int
	if usage.Usage != nil {
		promptT, complT, totalT = usage.Usage.PromptTokens, usage.Usage.CompletionTokens, usage.Usage.TotalTokens
	} else {
		// Fallback: estimate.
		promptT = estIn
		complT = 0
		totalT = promptT
	}
	realMicro, costUSD := pricing.CostMicroIDR(promptT, complT,
		model.PriceInUSDPer1M, model.PriceOutUSDPer1M, cfg.UsdToIDR, cfg.MarkupPercent)

	if err := e.Store.ReconcileHold(ctx, store.ReconcileHoldParams{
		UserID:   uid,
		Hold:     hold,
		RealCost: realMicro,
		RefType:  "usage_log",
		RefID:    middleware.RequestIDFrom(ctx),
		Meta: map[string]any{
			"model":    model.DisplayID,
			"provider": model.ProviderCode,
		},
	}); err != nil && lg != nil {
		lg.Error("reconcile hold", "error", err)
	}

	// Log usage.
	dur := int(time.Since(start).Milliseconds())
	rid := middleware.RequestIDFrom(ctx)
	if rid == "" {
		rid = uuid.NewString()
	}
	if err := e.Store.InsertUsageLog(ctx, store.InsertUsageLogParams{
		UserID:           uid,
		APIKeyID:         &keyID,
		RequestID:        rid,
		Endpoint:         "openai.chat",
		ModelDisplayID:   model.DisplayID,
		ProviderCode:     model.ProviderCode,
		UpstreamModelID:  model.UpstreamID,
		PromptTokens:     promptT,
		CompletionTokens: complT,
		TotalTokens:      totalT,
		CostUpstreamUSD:  costUSD,
		CostUserIDR:      realMicro,
		StatusCode:       resp.StatusCode,
		DurationMs:       dur,
		IsStream:         false,
	}); err != nil && lg != nil {
		lg.Error("insert usage log", "error", err)
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Gateway-Provider", model.ProviderCode)
	w.Header().Set("X-Gateway-Cost-IDR-Micro", fmt.Sprintf("%d", realMicro))
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBody)
}

// HandleListModels returns the public catalogue in OpenAI shape.
func (e *Engine) HandleListModels(w http.ResponseWriter, r *http.Request) {
	models, err := e.Store.ListModels(r.Context())
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}
	out := make([]map[string]any, 0, len(models))
	for _, m := range models {
		out = append(out, map[string]any{
			"id":       m.DisplayID,
			"object":   "model",
			"owned_by": m.ProviderCode,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"object": "list", "data": out})
}

// ----- helpers -----

// rewriteModel substitutes the user-facing display id with the upstream model id.
func rewriteModel(raw []byte, upstreamID string) []byte {
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return raw
	}
	generic["model"] = upstreamID
	out, err := json.Marshal(generic)
	if err != nil {
		return raw
	}
	return out
}

func concatMessages(msgs []map[string]any) string {
	var b strings.Builder
	for _, m := range msgs {
		if c, ok := m["content"].(string); ok {
			b.WriteString(c)
			b.WriteByte('\n')
		}
		if arr, ok := m["content"].([]any); ok {
			for _, p := range arr {
				if pm, ok := p.(map[string]any); ok {
					if t, ok := pm["text"].(string); ok {
						b.WriteString(t)
						b.WriteByte('\n')
					}
				}
			}
		}
	}
	return b.String()
}

func (e *Engine) decryptKey(enc []byte) (string, error) {
	if len(enc) == 0 {
		return "", nil
	}
	pt, err := crypto.Decrypt(e.MasterKey, enc)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

func (e *Engine) logFailure(
	ctx context.Context,
	displayID *string,
	m *store.Model,
	userID uuid.UUID, keyID *uuid.UUID,
	endpoint string, statusCode int, errCode string, durationMs int, isStream bool,
	_ *http.Request,
) error {
	rid := middleware.RequestIDFrom(ctx)
	if rid == "" {
		rid = uuid.NewString()
	}
	display := ""
	if displayID != nil {
		display = *displayID
	}
	provider := ""
	upstream := ""
	if m != nil {
		provider = m.ProviderCode
		upstream = m.UpstreamID
	}
	short := errCode
	if len(short) > 200 {
		short = short[:200]
	}
	return e.Store.InsertUsageLog(ctx, store.InsertUsageLogParams{
		UserID:          userID,
		APIKeyID:        keyID,
		RequestID:       rid,
		Endpoint:        endpoint,
		ModelDisplayID:  display,
		ProviderCode:    provider,
		UpstreamModelID: upstream,
		StatusCode:      statusCode,
		ErrorCode:       short,
		DurationMs:      durationMs,
		IsStream:        isStream,
	})
}
