-- +goose Up
-- +goose StatementBegin

-- ============ TOPUP / PAYMENT ============
CREATE TABLE topups (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id          uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  reference_id     text UNIQUE NOT NULL,
  trx_id           text,
  amount_idr       bigint NOT NULL,
  amount_charged   bigint,
  promo_code_id    uuid REFERENCES promo_codes(id) ON DELETE SET NULL,
  bonus_amount_idr bigint NOT NULL DEFAULT 0,
  channel_code     text NOT NULL,
  status           text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','paid','expired','failed','cancelled')),
  pay_url          text,
  payment_info     jsonb,
  expires_at       timestamptz,
  paid_at          timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX topups_user_idx ON topups (user_id, created_at DESC);
CREATE INDEX topups_status_idx ON topups (status);

CREATE TABLE webhook_events (
  id           bigserial PRIMARY KEY,
  source       text NOT NULL,
  event_type   text NOT NULL,
  signature_ok bool NOT NULL,
  payload      jsonb NOT NULL,
  trx_id       text,
  processed_at timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX webhook_events_trx_idx ON webhook_events (trx_id);

CREATE TABLE promo_redemptions (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  promo_code_id uuid NOT NULL REFERENCES promo_codes(id) ON DELETE RESTRICT,
  user_id       uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  topup_id      uuid REFERENCES topups(id) ON DELETE SET NULL,
  bonus_idr     bigint NOT NULL,
  status        text NOT NULL DEFAULT 'applied' CHECK (status IN ('applied','reverted')),
  created_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (promo_code_id, user_id, topup_id)
);
CREATE INDEX promo_redemptions_user_idx ON promo_redemptions (user_id, created_at DESC);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS promo_redemptions;
DROP TABLE IF EXISTS webhook_events;
DROP TABLE IF EXISTS topups;
-- +goose StatementEnd
