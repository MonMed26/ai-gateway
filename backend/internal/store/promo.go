package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PromoCode row.
type PromoCode struct {
	ID             uuid.UUID
	Code           string
	Kind           string // 'topup_bonus' | 'signup_credit'
	ValueMode      string // 'percent' | 'flat'
	ValueNum       float64
	MinTopupIDR    int64
	MaxBonusIDR    *int64
	MaxRedemptions *int
	MaxPerUser     int
	Redemptions    int
	StartsAt       *time.Time
	EndsAt         *time.Time
	Enabled        bool
	CreatedBy      *uuid.UUID
	CreatedAt      time.Time
}

// GetPromoByCode returns a promo or nil.
func (s *Store) GetPromoByCode(ctx context.Context, code string) (*PromoCode, error) {
	const q = `
		SELECT id, code, kind, value_mode, value_num, min_topup_idr, max_bonus_idr,
		       max_redemptions, max_per_user, redemptions, starts_at, ends_at,
		       enabled, created_by, created_at
		  FROM promo_codes WHERE code = $1
	`
	var p PromoCode
	err := s.DB.QueryRow(ctx, q, code).Scan(
		&p.ID, &p.Code, &p.Kind, &p.ValueMode, &p.ValueNum, &p.MinTopupIDR, &p.MaxBonusIDR,
		&p.MaxRedemptions, &p.MaxPerUser, &p.Redemptions, &p.StartsAt, &p.EndsAt,
		&p.Enabled, &p.CreatedBy, &p.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// CountUserPromoUsage returns how many times this user has redeemed this promo.
func (s *Store) CountUserPromoUsage(ctx context.Context, promoID, userID uuid.UUID) (int, error) {
	var n int
	err := s.DB.QueryRow(ctx,
		`SELECT count(*) FROM promo_redemptions
		  WHERE promo_code_id = $1 AND user_id = $2 AND status = 'applied'`,
		promoID, userID,
	).Scan(&n)
	return n, err
}

// IncrementPromoRedemptions returns true if the increment succeeded under the
// optional global cap. Atomic — safe under concurrency.
func (s *Store) IncrementPromoRedemptions(ctx context.Context, promoID uuid.UUID) (bool, error) {
	tag, err := s.DB.Exec(ctx, `
		UPDATE promo_codes
		   SET redemptions = redemptions + 1
		 WHERE id = $1
		   AND enabled = true
		   AND (starts_at IS NULL OR starts_at <= now())
		   AND (ends_at   IS NULL OR ends_at   >= now())
		   AND (max_redemptions IS NULL OR redemptions < max_redemptions)
	`, promoID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// DecrementPromoRedemptions reverts a previous increment (best-effort).
func (s *Store) DecrementPromoRedemptions(ctx context.Context, promoID uuid.UUID) error {
	_, err := s.DB.Exec(ctx,
		`UPDATE promo_codes SET redemptions = GREATEST(redemptions - 1, 0) WHERE id = $1`, promoID,
	)
	return err
}

// PromoRedemption row.
type PromoRedemption struct {
	ID          uuid.UUID
	PromoCodeID uuid.UUID
	UserID      uuid.UUID
	TopupID     *uuid.UUID
	BonusIDR    int64
	Status      string
	CreatedAt   time.Time
}

// CreatePromoRedemption ...
type CreatePromoRedemptionParams struct {
	PromoCodeID uuid.UUID
	UserID      uuid.UUID
	TopupID     *uuid.UUID
	BonusIDR    int64
}

// CreatePromoRedemption inserts a redemption row.
func (s *Store) CreatePromoRedemption(ctx context.Context, p CreatePromoRedemptionParams) (*PromoRedemption, error) {
	const q = `
		INSERT INTO promo_redemptions (promo_code_id, user_id, topup_id, bonus_idr)
		VALUES ($1, $2, $3, $4)
		RETURNING id, promo_code_id, user_id, topup_id, bonus_idr, status, created_at
	`
	var r PromoRedemption
	err := s.DB.QueryRow(ctx, q, p.PromoCodeID, p.UserID, p.TopupID, p.BonusIDR).Scan(
		&r.ID, &r.PromoCodeID, &r.UserID, &r.TopupID, &r.BonusIDR, &r.Status, &r.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &r, nil
}
