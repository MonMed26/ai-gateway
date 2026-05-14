// Package providers seeds the providers + models table on first boot.
package providers

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/ai-gateway/backend/internal/config"
	"github.com/ai-gateway/backend/internal/crypto"
	"github.com/ai-gateway/backend/internal/store"
)

// Definition is a static description of a known provider + its default catalog.
type Definition struct {
	Code      string
	Name      string
	BaseURL   string
	APIKeyEnv func(*config.Config) string
	Models    []ModelDef
}

// ModelDef describes a known upstream model with default pricing (admin can update later).
type ModelDef struct {
	UpstreamID         string
	DisplayID          string
	Family             string
	ContextWindow      int
	MaxOutput          int
	PriceInUSDPer1M    float64
	PriceOutUSDPer1M   float64
}

// KnownProviders is the seed catalogue. Keep prices conservative; admin can
// adjust via the dashboard once running.
var KnownProviders = []Definition{
	{
		Code: "openai", Name: "OpenAI",
		BaseURL: "https://api.openai.com/v1",
		APIKeyEnv: func(c *config.Config) string { return c.ProviderOpenAIKey },
		Models: []ModelDef{
			{UpstreamID: "gpt-4o-mini", DisplayID: "gpt-4o-mini", Family: "chat", ContextWindow: 128000, MaxOutput: 16384, PriceInUSDPer1M: 0.15, PriceOutUSDPer1M: 0.60},
			{UpstreamID: "gpt-4o", DisplayID: "gpt-4o", Family: "chat", ContextWindow: 128000, MaxOutput: 16384, PriceInUSDPer1M: 2.50, PriceOutUSDPer1M: 10.00},
		},
	},
	{
		Code: "anthropic", Name: "Anthropic",
		BaseURL: "https://api.anthropic.com/v1",
		APIKeyEnv: func(c *config.Config) string { return c.ProviderAnthropicKey },
		Models: []ModelDef{
			{UpstreamID: "claude-3-5-haiku-latest", DisplayID: "claude-3-5-haiku", Family: "chat", ContextWindow: 200000, MaxOutput: 8192, PriceInUSDPer1M: 0.80, PriceOutUSDPer1M: 4.00},
			{UpstreamID: "claude-3-5-sonnet-latest", DisplayID: "claude-3-5-sonnet", Family: "chat", ContextWindow: 200000, MaxOutput: 8192, PriceInUSDPer1M: 3.00, PriceOutUSDPer1M: 15.00},
		},
	},
	{
		Code: "google", Name: "Google Gemini",
		// Use Google's OpenAI-compatible base; works with our generic forwarder.
		BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai",
		APIKeyEnv: func(c *config.Config) string { return c.ProviderGoogleKey },
		Models: []ModelDef{
			{UpstreamID: "gemini-1.5-flash", DisplayID: "gemini-1.5-flash", Family: "chat", ContextWindow: 1000000, MaxOutput: 8192, PriceInUSDPer1M: 0.075, PriceOutUSDPer1M: 0.30},
			{UpstreamID: "gemini-1.5-pro", DisplayID: "gemini-1.5-pro", Family: "chat", ContextWindow: 2000000, MaxOutput: 8192, PriceInUSDPer1M: 1.25, PriceOutUSDPer1M: 5.00},
		},
	},
	{
		Code: "requesty", Name: "Requesty",
		BaseURL: "https://router.requesty.ai/v1",
		APIKeyEnv: func(c *config.Config) string { return c.ProviderRequestyKey },
		Models:   nil, // requesty hosts hundreds; admin may add as needed
	},
	{
		Code: "openrouter", Name: "OpenRouter",
		BaseURL: "https://openrouter.ai/api/v1",
		APIKeyEnv: func(c *config.Config) string { return c.ProviderOpenRouterKey },
		Models:   nil,
	},
	{
		Code: "deepseek", Name: "DeepSeek",
		BaseURL: "https://api.deepseek.com/v1",
		APIKeyEnv: func(c *config.Config) string { return c.ProviderDeepSeekKey },
		Models: []ModelDef{
			{UpstreamID: "deepseek-chat", DisplayID: "deepseek-chat", Family: "chat", ContextWindow: 64000, PriceInUSDPer1M: 0.27, PriceOutUSDPer1M: 1.10},
		},
	},
	{
		Code: "groq", Name: "Groq",
		BaseURL: "https://api.groq.com/openai/v1",
		APIKeyEnv: func(c *config.Config) string { return c.ProviderGroqKey },
		Models: []ModelDef{
			{UpstreamID: "llama-3.3-70b-versatile", DisplayID: "llama-3.3-70b", Family: "chat", ContextWindow: 128000, PriceInUSDPer1M: 0.59, PriceOutUSDPer1M: 0.79},
		},
	},
	{
		Code: "xai", Name: "xAI",
		BaseURL: "https://api.x.ai/v1",
		APIKeyEnv: func(c *config.Config) string { return c.ProviderXAIKey },
		Models: []ModelDef{
			{UpstreamID: "grok-2-latest", DisplayID: "grok-2", Family: "chat", ContextWindow: 131072, PriceInUSDPer1M: 2.00, PriceOutUSDPer1M: 10.00},
		},
	},
}

// Seed inserts/updates providers (and a small default model catalog) on every
// boot. Existing rows are preserved for fields the admin may have edited.
func Seed(ctx context.Context, lg *slog.Logger, st *store.Store, cfg *config.Config) error {
	masterKey, err := crypto.LoadMasterKey(cfg.MasterKey)
	if err != nil {
		return fmt.Errorf("master key: %w", err)
	}

	for i, def := range KnownProviders {
		var encKey []byte
		if k := def.APIKeyEnv(cfg); k != "" {
			ct, err := crypto.Encrypt(masterKey, []byte(k))
			if err != nil {
				return fmt.Errorf("encrypt key for %s: %w", def.Code, err)
			}
			encKey = ct
		}
		p, err := st.UpsertProvider(ctx, store.UpsertProviderParams{
			Code: def.Code, Name: def.Name, BaseURL: def.BaseURL,
			APIKeyEnc: encKey, Enabled: encKey != nil, Priority: 100 + i,
		})
		if err != nil {
			return fmt.Errorf("upsert provider %s: %w", def.Code, err)
		}
		for _, m := range def.Models {
			if err := st.UpsertModel(ctx, store.UpsertModelParams{
				ProviderID:       p.ID,
				UpstreamID:       m.UpstreamID,
				DisplayID:        m.DisplayID,
				Family:           m.Family,
				ContextWindow:    m.ContextWindow,
				MaxOutput:        m.MaxOutput,
				PriceInUSDPer1M:  m.PriceInUSDPer1M,
				PriceOutUSDPer1M: m.PriceOutUSDPer1M,
				Enabled:          true,
			}); err != nil {
				return fmt.Errorf("upsert model %s/%s: %w", def.Code, m.UpstreamID, err)
			}
		}
		if lg != nil {
			lg.Debug("seeded provider", "code", def.Code, "configured", encKey != nil, "models", len(def.Models))
		}
	}
	return nil
}
