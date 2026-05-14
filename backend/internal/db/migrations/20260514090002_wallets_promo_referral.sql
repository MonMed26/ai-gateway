-- +goose Up
-- +goose StatementBegin

-- ============ API KEYS ============
CREATE TABLE api_keys (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name         text NOT NULL,
  prefix       text NOT NULL,
  key_hash     bytea NOT NULL,
  last_used_at timestamptz,
  revoked_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX api_keys_key_hash_idx ON api_keys (key_hash);
CREATE INDEX api_keys_user_id_idx ON api_keys (user_id);

-- ============ WALLETS / LEDGER ============
CREATE TABLE wallets (
  user_id        uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  balance        bigint NOT NULL DEFAULT 0,
  bonus_balance  bigint NOT NULL DEFAULT 0,
  hold           bigint NOT NULL DEFAULT 0,
  updated_at     timestamptz NOT NULL DEFAULT now(),
  CHECK (balance >= 0),
  CHECK (bonus_balance >= 0),
  CHECK (hold >= 0)
);

CREATE TABLE wallet_ledger (
  id          bigserial PRIMARY KEY,
  user_id     uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  kind        text NOT NULL CHECK (kind IN (
                'topup','usage','refund','adjustment','hold','release',
                'promo_bonus','signup_credit','referral_commission','bonus_expired'
              )),
  bucket      text NOT NULL DEFAULT 'balance' CHECK (bucket IN ('balance','bonus')),
  amount      bigint NOT NULL,
  balance_after       bigint NOT NULL,
  bonus_balance_after bigint NOT NULL DEFAULT 0,
  ref_type    text,
  ref_id      text,
  meta        jsonb,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX wallet_ledger_user_id_idx ON wallet_ledger (user_id, created_at DESC);
CREATE INDEX wallet_ledger_ref_idx ON wallet_ledger (ref_type, ref_id);

-- ============ PROMO CODES ============
CREATE TABLE promo_codes (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  code            citext UNIQUE NOT NULL,
  kind            text NOT NULL CHECK (kind IN ('topup_bonus','signup_credit')),
  value_mode      text NOT NULL CHECK (value_mode IN ('percent','flat')),
  value_num       numeric(12,4) NOT NULL,
  min_topup_idr   bigint NOT NULL DEFAULT 0,
  max_bonus_idr   bigint,
  max_redemptions int,
  max_per_user    int  NOT NULL DEFAULT 1,
  redemptions     int  NOT NULL DEFAULT 0,
  starts_at       timestamptz,
  ends_at         timestamptz,
  enabled         bool NOT NULL DEFAULT true,
  created_by      uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX promo_codes_active_idx ON promo_codes (enabled, ends_at);

-- ============ REFERRAL CONFIG ============
CREATE TABLE referral_config (
  id                         int PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  enabled                    bool NOT NULL DEFAULT true,
  reward_mode                text NOT NULL DEFAULT 'first_topup_percent'
                             CHECK (reward_mode IN ('first_topup_percent','lifetime_spend_percent','flat_on_signup')),
  reward_percent             numeric(6,2) NOT NULL DEFAULT 10.00,
  reward_flat_idr            bigint NOT NULL DEFAULT 0,
  min_qualifying_topup_idr   bigint NOT NULL DEFAULT 10000,
  max_reward_per_event_idr   bigint DEFAULT 25000,
  max_reward_per_referee_idr bigint,
  referee_signup_bonus_idr   bigint NOT NULL DEFAULT 5000,
  updated_at                 timestamptz NOT NULL DEFAULT now()
);
INSERT INTO referral_config (id) VALUES (1) ON CONFLICT DO NOTHING;

CREATE TABLE referral_events (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  referrer_id   uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  referee_id    uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  event_kind    text NOT NULL CHECK (event_kind IN ('signup','first_topup','spend')),
  source_ref    text,
  reward_idr    bigint NOT NULL DEFAULT 0,
  status        text NOT NULL DEFAULT 'paid' CHECK (status IN ('paid','reverted','pending')),
  meta          jsonb,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX referral_events_referrer_idx ON referral_events (referrer_id, created_at DESC);
CREATE INDEX referral_events_referee_idx ON referral_events (referee_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS referral_events;
DROP TABLE IF EXISTS referral_config;
DROP TABLE IF EXISTS promo_codes;
DROP TABLE IF EXISTS wallet_ledger;
DROP TABLE IF EXISTS wallets;
DROP TABLE IF EXISTS api_keys;
-- +goose StatementEnd
