-- +goose Up
-- +goose StatementBegin

-- ============ PROVIDERS & MODELS ============
CREATE TABLE providers (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  code          text UNIQUE NOT NULL,
  name          text NOT NULL,
  base_url      text NOT NULL,
  api_key_enc   bytea,
  enabled       bool NOT NULL DEFAULT true,
  priority      int NOT NULL DEFAULT 100,
  meta          jsonb,
  created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE models (
  id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  provider_id           uuid NOT NULL REFERENCES providers(id) ON DELETE RESTRICT,
  upstream_id           text NOT NULL,
  display_id            text NOT NULL,
  family                text,
  context_window        int,
  max_output            int,
  price_in_usd_per_1m   numeric(12,4) NOT NULL DEFAULT 0,
  price_out_usd_per_1m  numeric(12,4) NOT NULL DEFAULT 0,
  price_per_call_usd    numeric(12,6) NOT NULL DEFAULT 0,
  enabled               bool NOT NULL DEFAULT true,
  meta                  jsonb,
  created_at            timestamptz NOT NULL DEFAULT now(),
  updated_at            timestamptz NOT NULL DEFAULT now(),
  UNIQUE (provider_id, upstream_id)
);
CREATE INDEX models_display_idx ON models (display_id);

CREATE TABLE model_routes (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  display_id  text NOT NULL,
  model_id    uuid NOT NULL REFERENCES models(id) ON DELETE CASCADE,
  priority    int  NOT NULL DEFAULT 100,
  enabled     bool NOT NULL DEFAULT true,
  UNIQUE (display_id, model_id)
);

-- ============ PRICING CONFIG ============
CREATE TABLE pricing_config (
  id              int PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  markup_percent  numeric(6,2) NOT NULL DEFAULT 30.00,
  usd_to_idr      numeric(10,2) NOT NULL DEFAULT 16500.00,
  min_topup_idr   bigint NOT NULL DEFAULT 10000,
  max_topup_idr   bigint NOT NULL DEFAULT 10000000,
  updated_at      timestamptz NOT NULL DEFAULT now()
);
INSERT INTO pricing_config (id) VALUES (1) ON CONFLICT DO NOTHING;

-- ============ USAGE LOGS ============
CREATE TABLE usage_logs (
  id                bigserial PRIMARY KEY,
  user_id           uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  api_key_id        uuid REFERENCES api_keys(id) ON DELETE SET NULL,
  request_id        text UNIQUE NOT NULL,
  endpoint          text NOT NULL,
  model_display_id  text NOT NULL,
  provider_code     text NOT NULL,
  upstream_model_id text NOT NULL,
  prompt_tokens     int NOT NULL DEFAULT 0,
  completion_tokens int NOT NULL DEFAULT 0,
  total_tokens      int NOT NULL DEFAULT 0,
  cost_upstream_usd numeric(14,8) NOT NULL DEFAULT 0,
  cost_user_idr     bigint NOT NULL DEFAULT 0,
  status_code       int  NOT NULL,
  error_code        text,
  duration_ms       int  NOT NULL,
  ttft_ms           int,
  is_stream         bool NOT NULL DEFAULT false,
  ip                inet,
  user_agent        text,
  meta              jsonb,
  created_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX usage_logs_user_idx ON usage_logs (user_id, created_at DESC);
CREATE INDEX usage_logs_model_idx ON usage_logs (model_display_id, created_at DESC);
CREATE INDEX usage_logs_created_idx ON usage_logs (created_at DESC);

-- ============ AUDIT ============
CREATE TABLE audit_logs (
  id         bigserial PRIMARY KEY,
  actor_id   uuid REFERENCES users(id) ON DELETE SET NULL,
  action     text NOT NULL,
  target     text,
  meta       jsonb,
  ip         inet,
  created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS usage_logs;
DROP TABLE IF EXISTS pricing_config;
DROP TABLE IF EXISTS model_routes;
DROP TABLE IF EXISTS models;
DROP TABLE IF EXISTS providers;
-- +goose StatementEnd
