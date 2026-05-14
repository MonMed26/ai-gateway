package gateway

import (
	"bufio"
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

	"github.com/ai-gateway/backend/internal/httpx"
	"github.com/ai-gateway/backend/internal/middleware"
	"github.com/ai-gateway/backend/internal/pricing"
	"github.com/ai-gateway/backend/internal/store"
)

// HandleChatCompletionsStream serves streaming chat completions over SSE.
//
// Strategy:
//  1. Auth + lookup model + estimate hold (same as non-stream).
//  2. Inject stream_options.include_usage=true so OpenAI returns final usage.
//  3. Forward upstream and pump chunks line-by-line.
//  4. Capture usage from the final chunk; reconcile after [DONE].
//  5. On client disconnect, cancel upstream and reconcile with whatever usage we
//     have (or estimate if none).
func (e *Engine) HandleChatCompletionsStream(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	lg := middleware.LoggerFrom(r.Context(), nil)
	ctx := r.Context()

	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest("read body"))
		return
	}

	var req chatCompletionsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest("invalid json"))
		return
	}
	if !req.Stream {
		// Caller didn't ask for stream — fall back to the unary handler.
		e.HandleChatCompletions(w, r)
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

	// Estimate hold.
	promptText := concatMessages(req.Messages)
	estIn := pricing.EstimatePromptTokens(promptText)
	estOut := 1024
	if req.MaxTokens != nil && *req.MaxTokens > 0 {
		estOut = *req.MaxTokens
	}
	estMicro, _ := pricing.CostMicroIDR(estIn, estOut,
		model.PriceInUSDPer1M, model.PriceOutUSDPer1M, cfg.UsdToIDR, cfg.MarkupPercent)
	holdMicro := estMicro + estMicro/5
	if holdMicro <= 0 {
		holdMicro = 1_000_000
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

	// Inject stream_options.include_usage=true.
	bodyOut := injectIncludeUsage(rewriteModel(body, model.UpstreamID))

	upstreamURL := strings.TrimRight(model.ProviderBaseURL, "/") + "/chat/completions"
	upReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, upstreamURL, bytes.NewReader(bodyOut))
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("Accept", "text/event-stream")
	if apiKey, err := e.decryptKey(model.ProviderAPIKeyEnc); err == nil && apiKey != "" {
		upReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := e.HTTP.Do(upReq)
	if err != nil {
		_ = e.Store.ReleaseHold(ctx, uid, hold)
		httpx.WriteError(w, httpx.ErrUpstream(err.Error()))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		_ = e.Store.ReleaseHold(ctx, uid, hold)
		errBody, _ := io.ReadAll(resp.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(errBody)
		return
	}

	// SSE response headers.
	flusher, ok := w.(http.Flusher)
	if !ok {
		_ = e.Store.ReleaseHold(ctx, uid, hold)
		httpx.WriteError(w, httpx.ErrInternal("streaming not supported"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Gateway-Provider", model.ProviderCode)
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var capturedUsage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	}
	var ttft int
	first := true

	for scanner.Scan() {
		line := scanner.Bytes()
		if first && len(line) > 0 {
			ttft = int(time.Since(start).Milliseconds())
			first = false
		}

		// Forward as-is (preserve framing).
		if _, err := w.Write(append(line, '\n')); err != nil {
			break
		}
		flusher.Flush()

		// Capture usage from data lines.
		if dataLine, ok := bytes.CutPrefix(line, []byte("data: ")); ok {
			payload := bytes.TrimSpace(dataLine)
			if bytes.Equal(payload, []byte("[DONE]")) {
				continue
			}
			var chunk struct {
				Usage *struct {
					PromptTokens     int `json:"prompt_tokens"`
					CompletionTokens int `json:"completion_tokens"`
					TotalTokens      int `json:"total_tokens"`
				} `json:"usage,omitempty"`
			}
			if err := json.Unmarshal(payload, &chunk); err == nil && chunk.Usage != nil {
				capturedUsage = chunk.Usage
			}
		}
	}
	if err := scanner.Err(); err != nil && lg != nil {
		lg.Warn("sse scanner", "error", err)
	}

	// Reconcile.
	var promptT, complT, totalT int
	if capturedUsage != nil {
		promptT, complT, totalT = capturedUsage.PromptTokens, capturedUsage.CompletionTokens, capturedUsage.TotalTokens
	} else {
		// Best-effort fallback.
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
			"stream":   true,
		},
	}); err != nil && lg != nil {
		lg.Error("reconcile (stream)", "error", err)
	}

	dur := int(time.Since(start).Milliseconds())
	rid := middleware.RequestIDFrom(ctx)
	if rid == "" {
		rid = uuid.NewString()
	}
	ttftPtr := &ttft
	if ttft == 0 {
		ttftPtr = nil
	}
	_ = e.Store.InsertUsageLog(ctx, store.InsertUsageLogParams{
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
		TTFTMs:           ttftPtr,
		IsStream:         true,
	})

	// suppress unused
	_ = context.Canceled
}

// injectIncludeUsage rewrites the body to contain stream_options.include_usage=true.
func injectIncludeUsage(raw []byte) []byte {
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return raw
	}
	opts, ok := generic["stream_options"].(map[string]any)
	if !ok {
		opts = map[string]any{}
	}
	opts["include_usage"] = true
	generic["stream_options"] = opts
	out, err := json.Marshal(generic)
	if err != nil {
		return raw
	}
	return out
}
