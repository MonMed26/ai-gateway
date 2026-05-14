// Package promo handles promo code validation, bonus calculation, and
// redemption bookkeeping. It is consumed by:
//   - register flow (signup_credit)
//   - topup creation (topup_bonus preview + reserve)
//   - paymenku webhook (apply on paid)
package promo

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ai-gateway/backend/internal/store"
)

// Service ...
type Service struct {
	Store *store.Store
	NowFn func() time.Time
}

// New ...
func New(s *store.Store) *Service {
	return &Service{Store: s, NowFn: time.Now}
}

// Common errors.
var (
	ErrPromoNotFound      = errors.New("promo code not found")
	ErrPromoDisabled      = errors.New("promo code is disabled")
	ErrPromoNotInWindow   = errors.New("promo code not active")
	ErrPromoQuotaExceeded = errors.New("promo code quota exceeded")
	ErrPromoMaxPerUser    = errors.New("promo code already used")
	ErrPromoMinAmount     = errors.New("amount below minimum for promo")
	ErrPromoWrongKind     = errors.New("promo code not applicable here")
)

// CalcResult of a topup_bonus or signup_credit calculation.
type CalcResult struct {
	Promo    *store.PromoCode
	BonusIDR int64
}

// Normalize lowercases and trims a code.
func Normalize(code string) string {
	return strings.ToLower(strings.TrimSpace(code))
}

// validateCommon runs window/enabled/quota/per-user checks.
func (s *Service) validateCommon(ctx context.Context, p *store.PromoCode, userID uuid.UUID) error {
	if !p.Enabled {
		return ErrPromoDisabled
	}
	now := s.NowFn()
	if p.StartsAt != nil && now.Before(*p.StartsAt) {
		return ErrPromoNotInWindow
	}
	if p.EndsAt != nil && now.After(*p.EndsAt) {
		return ErrPromoNotInWindow
	}
	if p.MaxRedemptions != nil && p.Redemptions >= *p.MaxRedemptions {
		return ErrPromoQuotaExceeded
	}
	if userID != uuid.Nil {
		used, err := s.Store.CountUserPromoUsage(ctx, p.ID, userID)
		if err != nil {
			return err
		}
		if used >= p.MaxPerUser {
			return ErrPromoMaxPerUser
		}
	}
	return nil
}

// PreviewTopupBonus validates a topup_bonus code and computes the bonus IDR
// (without applying it). Used by /api/promo/validate and topup creation.
func (s *Service) PreviewTopupBonus(ctx context.Context, code string, userID uuid.UUID, amountIDR int64) (*CalcResult, error) {
	if amountIDR <= 0 {
		return nil, ErrPromoMinAmount
	}
	p, err := s.Store.GetPromoByCode(ctx, Normalize(code))
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, ErrPromoNotFound
	}
	if p.Kind != "topup_bonus" {
		return nil, ErrPromoWrongKind
	}
	if amountIDR < p.MinTopupIDR {
		return nil, ErrPromoMinAmount
	}
	if err := s.validateCommon(ctx, p, userID); err != nil {
		return nil, err
	}
	bonus := computeBonus(p, amountIDR)
	return &CalcResult{Promo: p, BonusIDR: bonus}, nil
}

// PreviewSignupCredit validates a signup_credit code (no per-user check yet
// because the user hasn't been created).
func (s *Service) PreviewSignupCredit(ctx context.Context, code string) (*CalcResult, error) {
	p, err := s.Store.GetPromoByCode(ctx, Normalize(code))
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, ErrPromoNotFound
	}
	if p.Kind != "signup_credit" {
		return nil, ErrPromoWrongKind
	}
	if err := s.validateCommon(ctx, p, uuid.Nil); err != nil {
		return nil, err
	}
	if p.ValueMode != "flat" {
		return nil, ErrPromoWrongKind
	}
	return &CalcResult{Promo: p, BonusIDR: int64(p.ValueNum)}, nil
}

// computeBonus returns the bonus IDR (capped) for a given promo and amount.
func computeBonus(p *store.PromoCode, amountIDR int64) int64 {
	var bonus int64
	switch p.ValueMode {
	case "percent":
		bonus = int64(float64(amountIDR) * p.ValueNum / 100.0)
	case "flat":
		bonus = int64(p.ValueNum)
	default:
		return 0
	}
	if p.MaxBonusIDR != nil && *p.MaxBonusIDR > 0 && bonus > *p.MaxBonusIDR {
		bonus = *p.MaxBonusIDR
	}
	if bonus < 0 {
		bonus = 0
	}
	return bonus
}

// ApplySignupCredit reserves and applies a signup_credit promo for a user.
// Increments counter atomically, inserts redemption, and credits bonus_balance.
func (s *Service) ApplySignupCredit(ctx context.Context, code string, userID uuid.UUID) (int64, error) {
	calc, err := s.PreviewSignupCredit(ctx, code)
	if err != nil {
		return 0, err
	}
	ok, err := s.Store.IncrementPromoRedemptions(ctx, calc.Promo.ID)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, ErrPromoQuotaExceeded
	}
	if _, err := s.Store.CreatePromoRedemption(ctx, store.CreatePromoRedemptionParams{
		PromoCodeID: calc.Promo.ID,
		UserID:      userID,
		BonusIDR:    calc.BonusIDR,
	}); err != nil {
		_ = s.Store.DecrementPromoRedemptions(ctx, calc.Promo.ID)
		return 0, err
	}
	if err := s.Store.CreditBonus(ctx, store.AppendLedgerParams{
		UserID:  userID,
		Kind:    store.LedgerSignupCredit,
		Bucket:  store.BucketBonus,
		Amount:  calc.BonusIDR * 1_000_000, // micro-IDR
		RefType: "promo_redemption",
		RefID:   calc.Promo.ID.String(),
	}); err != nil {
		return 0, err
	}
	return calc.BonusIDR, nil
}
