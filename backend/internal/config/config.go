// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv               string `env:"APP_ENV"               envDefault:"development"`
	AppPort              string `env:"APP_PORT"              envDefault:"8080"`
	LogLevel             string `env:"APP_LOG_LEVEL"         envDefault:"info"`
	PublicGatewayURL     string `env:"APP_PUBLIC_GATEWAY_URL" envDefault:"http://api.localhost"`
	PublicDashboardURL   string `env:"APP_PUBLIC_DASHBOARD_URL" envDefault:"http://app.localhost"`

	DatabaseURL string `env:"DATABASE_URL,required"`
	RedisURL    string `env:"REDIS_URL,required"`

	MasterKey     string `env:"MASTER_KEY,required"`
	SessionSecret string `env:"SESSION_SECRET,required"`

	SessionCookieName   string `env:"SESSION_COOKIE_NAME"   envDefault:"gw_session"`
	SessionCookieDomain string `env:"SESSION_COOKIE_DOMAIN" envDefault:""`
	SessionTTLHours     int    `env:"SESSION_TTL_HOURS"     envDefault:"720"`

	GoogleOAuthClientID     string `env:"GOOGLE_OAUTH_CLIENT_ID"`
	GoogleOAuthClientSecret string `env:"GOOGLE_OAUTH_CLIENT_SECRET"`
	GoogleOAuthRedirectURL  string `env:"GOOGLE_OAUTH_REDIRECT_URL"`

	SMTPHost     string `env:"SMTP_HOST"`
	SMTPPort     int    `env:"SMTP_PORT"     envDefault:"587"`
	SMTPUser     string `env:"SMTP_USER"`
	SMTPPassword string `env:"SMTP_PASSWORD"`
	SMTPFrom     string `env:"SMTP_FROM"`

	PaymenkuBaseURL       string `env:"PAYMENKU_BASE_URL"       envDefault:"https://paymenku.com/api/v1"`
	PaymenkuAPIKey        string `env:"PAYMENKU_API_KEY"`
	PaymenkuWebhookSecret string `env:"PAYMENKU_WEBHOOK_SECRET"`

	// Optional seed keys used on first boot when providers table is empty.
	ProviderOpenAIKey     string `env:"PROVIDER_OPENAI_KEY"`
	ProviderAnthropicKey  string `env:"PROVIDER_ANTHROPIC_KEY"`
	ProviderGoogleKey     string `env:"PROVIDER_GOOGLE_KEY"`
	ProviderRequestyKey   string `env:"PROVIDER_REQUESTY_KEY"`
	ProviderOpenRouterKey string `env:"PROVIDER_OPENROUTER_KEY"`
	ProviderDeepSeekKey   string `env:"PROVIDER_DEEPSEEK_KEY"`
	ProviderGroqKey       string `env:"PROVIDER_GROQ_KEY"`
	ProviderXAIKey        string `env:"PROVIDER_XAI_KEY"`
}

// Load reads .env (if present) and parses environment variables.
// .env is opt-in for local dev; in production env vars are passed directly.
func Load() (*Config, error) {
	_ = godotenv.Load() // ignore error: .env optional
	_ = godotenv.Load("../.env")

	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return &cfg, nil
}

// IsProduction reports whether app is running in production mode.
func (c *Config) IsProduction() bool { return c.AppEnv == "production" }
