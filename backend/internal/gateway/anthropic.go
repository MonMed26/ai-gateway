package gateway

import (
	"bufio"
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

// anthropicMessagesRequest captures the fields we need from the Anthropic-style body.
type anthropicMessagesRequest struct {
	Model     string                   `json:"model"`
	MaxTokens int                      `json:"max_tokens"`
	System    any                      `json:"system,omitempty"`
	Messages  []map[string]any         `json:"messages"`
	Stream    bool                     `json:"stream,omitempty"`
}

// HandleAnthropicMessages forwards Anthropic Messages requests to a provider
// whose model maps to Anthropic. Supports both unary and streaming responses.
//
// In M5 we require the resolved model's provider to natively speak Anthropic
// (provider_code == "anthropic"). Cross-format translation is left for a later
// iteration so we can ship a real-world working surface today.
func (e *Engine) HandleAnthropicMessages(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	lg := middleware.LoggerFrom(r.Context(), nil)
	ctx := r.Context()

	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		httpx.WriteError(w, httpx.ErrBadRequest("read body"))
		return
	}
	var req anthropicMessagesRequest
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
	if model.ProviderCode != "anthropic" {
		// In M5 we only support direct passthrough. Translation comes later.
		httpx.WriteError(w, httpx.ErrBadRequest(
			"model is not served by an anthropic-native provider; use /v1/chat/completions instead",
		))
		return
	}

	cfg, err := e.Store.GetPricingConfig(ctx)
	if err != nil {
		httpx.WriteError(w, httpx.ErrInternal(err.Error()))
		return
	}

	estIn := pricing.EstimatePromptTokens(concatAnthropicMessages(req.Messages, req.System))
	estOut := req.MaxTokens
	if estOut <= 0 {
		estOut = 1024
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

	bodyOut := rewriteModel(body, model.UpstreamID)

	upstreamURL := strings.TrimRight(model.ProviderBaseURL, "/") + "/messages"
	upReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, upstreamURL, bytes.NewReader(bodyOut))
	upReq.Header.Set("Content-Type", "application/json")
	if req.Stream {
		upReq.Header.Set("Accept", "text/event-stream")
	} else {
		upReq.Header.Set("Accept", "application/json")
	}
	if v := r.Header.Get("Anthropic-Version"); v != "" {
		upReq.Header.Set("Anthropic-Version", v)
	} else {
		upReq.Header.Set("Anthropic-Version", "2023-06-01")
	}
	if apiKey, err := e.decryptKey(model.ProviderAPIKeyEnc); err == nil && apiKey != "" {
		upReq.Header.Set("x-api-key", apiKey)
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

	// Stream vs unary path.
	var promptT, complT, totalT int
	var ttft int

	if req.Stream {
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
		first := true
		for scanner.Scan() {
			line := scanner.Bytes()
			if first && len(line) > 0 {
				ttft = int(time.Since(start).Milliseconds())
				first = false
			}
			if _, err := w.Write(append(line, '\n')); err != nil {
				break
			}
			flusher.Flush()
			// Anthropic stream sends `data: {"type":"message_delta","usage":{"input_tokens":N,"output_tokens":N}}`
			// or `message_start` with input_tokens, and `message_stop` with totals.
			if dataLine, ok := bytes.CutPrefix(line, []byte("data: ")); ok {
				payload := bytes.TrimSpace(dataLine)
				var ev struct {
					Type    string `json:"type"`
					Message struct {
						Usage struct {
							InputTokens  int `json:"input_tokens"`
							OutputTokens int `json:"output_tokens"`
						} `json:"usage"`
					} `json:"message"`
					Usage struct {
						InputTokens  int `json:"input_tokens"`
						OutputTokens int `json:"output_tokens"`
					} `json:"usage"`
				}
				if err := json.Unmarshal(payload, &ev); err == nil {
					if ev.Message.Usage.InputTokens > 0 {
						promptT = ev.Message.Usage.InputTokens
					}
					if ev.Usage.OutputTokens > 0 {
						complT = ev.Usage.OutputTokens
					}
					if ev.Usage.InputTokens > 0 {
						promptT = ev.Usage.InputTokens
					}
				}
			}
		}
		if err := scanner.Err(); err != nil && lg != nil {
			lg.Warn("anthropic sse scanner", "error", err)
		}
		totalT = promptT + complT
	} else {
		respBody, err := io.ReadAll(resp.Body)
		if err != nil {
			_ = e.Store.ReleaseHold(ctx, uid, hold)
			httpx.WriteError(w, httpx.ErrUpstream("read upstream: "+err.Error()))
			return
		}
		var unary struct {
			Usage struct {
				InputTokens  int `json:"input_tokens"`
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
		}
		_ = json.Unmarshal(respBody, &unary)
		promptT = unary.Usage.InputTokens
		complT = unary.Usage.OutputTokens
		totalT = promptT + complT
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Gateway-Provider", model.ProviderCode)
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(respBody)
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
			"stream":   req.Stream,
		},
	}); err != nil && lg != nil {
		lg.Error("anthropic reconcile", "error", err)
	}

	dur := int(time.Since(start).Milliseconds())
	rid := middleware.RequestIDFrom(ctx)
	if rid == "" {
		rid = uuid.NewString()
	}
	var ttftPtr *int
	if ttft > 0 {
		ttftPtr = &ttft
	}
	_ = e.Store.InsertUsageLog(ctx, store.InsertUsageLogParams{
		UserID:           uid,
		APIKeyID:         &keyID,
		RequestID:        rid,
		Endpoint:         "anthropic.messages",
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
		IsStream:         req.Stream,
	})
}

func concatAnthropicMessages(msgs []map[string]any, system any) string {
	var b strings.Builder
	switch v := system.(type) {
	case string:
		b.WriteString(v)
		b.WriteByte('\n')
	case []any:
		for _, p := range v {
			if pm, ok := p.(map[string]any); ok {
				if t, ok := pm["text"].(string); ok {
					b.WriteString(t)
					b.WriteByte('\n')
				}
			}
		}
	}
	for _, m := range msgs {
		if c, ok := m["content"].(string); ok {
			b.WriteString(c)
			b.WriteByte('\n')
			continue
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
