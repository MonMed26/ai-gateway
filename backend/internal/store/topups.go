package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Topup row.
type Topup struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	ReferenceID    string
	TrxID          *string
	AmountIDR      int64
	AmountCharged  *int64
	PromoCodeID    *uuid.UUID
	BonusAmountIDR int64
	ChannelCode    string
	Status         string
	PayURL         *string
	PaymentInfo    json.RawMessage
	ExpiresAt      *time.Time
	PaidAt         *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// CreateTopupParams ...
type CreateTopupParams struct {
	UserID         uuid.UUID
	ReferenceID    string
	AmountIDR      int64
	ChannelCode    string
	PromoCodeID    *uuid.UUID
	BonusAmountIDR int64
}

// CreateTopup inserts a pending topup.
func (s *Store) CreateTopup(ctx context.Context, p CreateTopupParams) (*Topup, error) {
	const q = `
		INSERT INTO topups (user_id, reference_id, amount_idr, channel_code, promo_code_id, bonus_amount_idr)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, user_id, reference_id, trx_id, amount_idr, amount_charged,
		          promo_code_id, bonus_amount_idr, channel_code, status, pay_url,
		          payment_info, expires_at, paid_at, created_at, updated_at
	`
	var t Topup
	err := s.DB.QueryRow(ctx, q,
		p.UserID, p.ReferenceID, p.AmountIDR, p.ChannelCode, p.PromoCodeID, p.BonusAmountIDR,
	).Scan(
		&t.ID, &t.UserID, &t.ReferenceID, &t.TrxID, &t.AmountIDR, &t.AmountCharged,
		&t.PromoCodeID, &t.BonusAmountIDR, &t.ChannelCode, &t.Status, &t.PayURL,
		&t.PaymentInfo, &t.ExpiresAt, &t.PaidAt, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// UpdateTopupAfterCreate stores the upstream paymenku response.
type UpdateTopupAfterCreateParams struct {
	ID          uuid.UUID
	TrxID       string
	PayURL      string
	PaymentInfo json.RawMessage
	ExpiresAt   *time.Time
}

// UpdateTopupAfterCreate ...
func (s *Store) UpdateTopupAfterCreate(ctx context.Context, p UpdateTopupAfterCreateParams) error {
	_, err := s.DB.Exec(ctx, `
		UPDATE topups SET
		  trx_id = $2, pay_url = $3, payment_info = $4, expires_at = $5, updated_at = now()
		WHERE id = $1
	`, p.ID, p.TrxID, p.PayURL, p.PaymentInfo, p.ExpiresAt)
	return err
}

// GetTopupByTrxID looks up by paymenku trx_id.
func (s *Store) GetTopupByTrxID(ctx context.Context, trxID string) (*Topup, error) {
	const q = `
		SELECT id, user_id, reference_id, trx_id, amount_idr, amount_charged,
		       promo_code_id, bonus_amount_idr, channel_code, status, pay_url,
		       payment_info, expires_at, paid_at, created_at, updated_at
		  FROM topups WHERE trx_id = $1
	`
	var t Topup
	err := s.DB.QueryRow(ctx, q, trxID).Scan(
		&t.ID, &t.UserID, &t.ReferenceID, &t.TrxID, &t.AmountIDR, &t.AmountCharged,
		&t.PromoCodeID, &t.BonusAmountIDR, &t.ChannelCode, &t.Status, &t.PayURL,
		&t.PaymentInfo, &t.ExpiresAt, &t.PaidAt, &t.CreatedAt, &t.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// GetTopupByReference looks up by our reference_id.
func (s *Store) GetTopupByReference(ctx context.Context, ref string) (*Topup, error) {
	const q = `
		SELECT id, user_id, reference_id, trx_id, amount_idr, amount_charged,
		       promo_code_id, bonus_amount_idr, channel_code, status, pay_url,
		       payment_info, expires_at, paid_at, created_at, updated_at
		  FROM topups WHERE reference_id = $1
	`
	var t Topup
	err := s.DB.QueryRow(ctx, q, ref).Scan(
		&t.ID, &t.UserID, &t.ReferenceID, &t.TrxID, &t.AmountIDR, &t.AmountCharged,
		&t.PromoCodeID, &t.BonusAmountIDR, &t.ChannelCode, &t.Status, &t.PayURL,
		&t.PaymentInfo, &t.ExpiresAt, &t.PaidAt, &t.CreatedAt, &t.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ListTopups returns the user's topups.
func (s *Store) ListTopups(ctx context.Context, userID uuid.UUID, limit int) ([]Topup, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.DB.Query(ctx, `
		SELECT id, user_id, reference_id, trx_id, amount_idr, amount_charged,
		       promo_code_id, bonus_amount_idr, channel_code, status, pay_url,
		       payment_info, expires_at, paid_at, created_at, updated_at
		  FROM topups WHERE user_id = $1
		 ORDER BY created_at DESC LIMIT $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Topup
	for rows.Next() {
		var t Topup
		if err := rows.Scan(
			&t.ID, &t.UserID, &t.ReferenceID, &t.TrxID, &t.AmountIDR, &t.AmountCharged,
			&t.PromoCodeID, &t.BonusAmountIDR, &t.ChannelCode, &t.Status, &t.PayURL,
			&t.PaymentInfo, &t.ExpiresAt, &t.PaidAt, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// MarkTopupPaid is intentionally not exposed standalone — see RecordPaidTopup
// for the atomic credit + status flip. This helper is the small piece that
// updates topup status only (e.g. for cancelled/expired).
func (s *Store) UpdateTopupStatus(ctx context.Context, id uuid.UUID, status string) error {
	_, err := s.DB.Exec(ctx,
		`UPDATE topups SET status = $2, updated_at = now() WHERE id = $1`,
		id, status,
	)
	return err
}

// ----- webhook events (audit + dedupe) -----

// RecordWebhookEvent inserts an audit log of an inbound webhook.
type RecordWebhookEventParams struct {
	Source      string
	EventType   string
	SignatureOK bool
	Payload     json.RawMessage
	TrxID       string
}

// RecordWebhookEvent ...
func (s *Store) RecordWebhookEvent(ctx context.Context, p RecordWebhookEventParams) (int64, error) {
	var id int64
	err := s.DB.QueryRow(ctx,
		`INSERT INTO webhook_events (source, event_type, signature_ok, payload, trx_id)
		 VALUES ($1, $2, $3, $4, NULLIF($5, ''))
		 RETURNING id`,
		p.Source, p.EventType, p.SignatureOK, p.Payload, p.TrxID,
	).Scan(&id)
	return id, err
}

// MarkWebhookProcessed flips processed_at.
func (s *Store) MarkWebhookProcessed(ctx context.Context, id int64) error {
	_, err := s.DB.Exec(ctx,
		`UPDATE webhook_events SET processed_at = now() WHERE id = $1`, id,
	)
	return err
}
