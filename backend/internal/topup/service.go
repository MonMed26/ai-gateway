// Package topup orchestrates wallet topups via Paymenku.
package topup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ai-gateway/backend/internal/paymenku"
	"github.com/ai-gateway/backend/internal/promo"
	"github.com/ai-gateway/backend/internal/referral"
	"github.com/ai-gateway/backend/internal/store"
)

// Service ...
type Service struct {
	Store    *store.Store
	Paymenku *paymenku.Client
	Promo    *promo.Service
	Referral *referral.Service
	Logger   *slog.Logger
	NowFn    func() time.Time
	// Limits cached locally; refreshed from pricing_config periodically (M3 keep simple).
	MinTopupIDR int64
	MaxTopupIDR int64
	ReturnURL   string
}

// New ...
func New(s *store.Store, p *paymenku.Client, pr *promo.Service, ref *referral.Service) *Service {
	return &Service{Store: s, Paymenku: p, Promo: pr, Referral: ref, NowFn: time.Now}
}

// CreateRequest ...
type CreateRequest struct {
	UserID        uuid.UUID
	UserEmail     string
	UserName      string
	UserPhone     string
	AmountIDR     int64
	ChannelCode   string
	PromoCode     string // optional
	ReturnURL     string
}

// CreateResult ...
type CreateResult struct {
	Topup     *store.Topup
	BonusIDR  int64
	PayURL    string
}

// Common errors.
var (
	ErrAmountTooSmall = errors.New("amount below minimum")
	ErrAmountTooLarge = errors.New("amount above maximum")
)

// Create reserves a topup row, applies optional promo (preview only — actual
// bonus credit happens on webhook paid), and calls paymenku to obtain pay_url.
func (s *Service) Create(ctx context.Context, in CreateRequest) (*CreateResult, error) {
	if in.AmountIDR < s.minIDR() {
		return nil, fmt.Errorf("%w (min %d)", ErrAmountTooSmall, s.minIDR())
	}
	if in.AmountIDR > s.maxIDR() {
		return nil, fmt.Errorf("%w (max %d)", ErrAmountTooLarge, s.maxIDR())
	}
	if strings.TrimSpace(in.ChannelCode) == "" {
		return nil, errors.New("channel_code required")
	}

	var promoID *uuid.UUID
	var bonus int64
	if c := strings.TrimSpace(in.PromoCode); c != "" {
		calc, err := s.Promo.PreviewTopupBonus(ctx, c, in.UserID, in.AmountIDR)
		if err != nil {
			return nil, fmt.Errorf("promo: %w", err)
		}
		pid := calc.Promo.ID
		promoID = &pid
		bonus = calc.BonusIDR
	}

	ref := "TOP-" + strings.ToUpper(uuid.NewString()[:8])
	t, err := s.Store.CreateTopup(ctx, store.CreateTopupParams{
		UserID:         in.UserID,
		ReferenceID:    ref,
		AmountIDR:      in.AmountIDR,
		ChannelCode:    in.ChannelCode,
		PromoCodeID:    promoID,
		BonusAmountIDR: bonus,
	})
	if err != nil {
		return nil, err
	}

	resp, err := s.Paymenku.CreateTransaction(ctx, &paymenku.CreateTransactionRequest{
		ReferenceID:   ref,
		Amount:        in.AmountIDR,
		CustomerName:  in.UserName,
		CustomerEmail: in.UserEmail,
		CustomerPhone: in.UserPhone,
		ChannelCode:   in.ChannelCode,
		ReturnURL:     orStr(in.ReturnURL, s.ReturnURL),
	})
	if err != nil {
		_ = s.Store.UpdateTopupStatus(ctx, t.ID, "failed")
		return nil, fmt.Errorf("create paymenku transaction: %w", err)
	}

	if err := s.Store.UpdateTopupAfterCreate(ctx, store.UpdateTopupAfterCreateParams{
		ID:          t.ID,
		TrxID:       resp.TrxID,
		PayURL:      resp.PayURL,
		PaymentInfo: resp.PaymentInfo,
	}); err != nil {
		return nil, err
	}

	return &CreateResult{Topup: t, BonusIDR: bonus, PayURL: resp.PayURL}, nil
}

// HandlePaid is called by the webhook receiver when a paid event arrives.
// It credits the wallet, applies any promo bonus, increments redemption counter,
// and is idempotent.
func (s *Service) HandlePaid(ctx context.Context, trxID string, payload json.RawMessage) error {
	t, err := s.Store.GetTopupByTrxID(ctx, trxID)
	if err != nil {
		return err
	}
	if t == nil {
		return fmt.Errorf("topup not found for trx_id=%s", trxID)
	}
	if t.Status == "paid" {
		return nil // idempotent
	}

	// Atomic: flip topup -> paid, but only if it is currently pending.
	tag, err := s.Store.DB.Exec(ctx, `
		UPDATE topups SET status = 'paid', paid_at = now(), updated_at = now()
		WHERE id = $1 AND status = 'pending'
	`, t.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		// already processed concurrently
		return nil
	}

	// Credit real balance.
	if err := s.Store.CreditBalance(ctx, store.AppendLedgerParams{
		UserID:  t.UserID,
		Kind:    store.LedgerTopup,
		Bucket:  store.BucketBalance,
		Amount:  t.AmountIDR * 1_000_000,
		RefType: "topup",
		RefID:   t.ID.String(),
	}); err != nil {
		return err
	}

	// Apply promo bonus (best-effort; failures don't unwind the topup).
	if t.PromoCodeID != nil && t.BonusAmountIDR > 0 {
		ok, err := s.Store.IncrementPromoRedemptions(ctx, *t.PromoCodeID)
		if err == nil && ok {
			if _, err := s.Store.CreatePromoRedemption(ctx, store.CreatePromoRedemptionParams{
				PromoCodeID: *t.PromoCodeID,
				UserID:      t.UserID,
				TopupID:     &t.ID,
				BonusIDR:    t.BonusAmountIDR,
			}); err == nil {
				_ = s.Store.CreditBonus(ctx, store.AppendLedgerParams{
					UserID:  t.UserID,
					Kind:    store.LedgerPromoBonus,
					Bucket:  store.BucketBonus,
					Amount:  t.BonusAmountIDR * 1_000_000,
					RefType: "topup",
					RefID:   t.ID.String(),
				})
			} else {
				_ = s.Store.DecrementPromoRedemptions(ctx, *t.PromoCodeID)
			}
		}
	}

	// TODO M6: trigger referral_events for first_topup_percent / lifetime modes.
	if s.Referral != nil {
		s.Referral.OnFirstTopup(ctx, s.Logger, t.UserID, t.AmountIDR, t.ID)
	}
	_ = payload
	return nil
}

func (s *Service) minIDR() int64 {
	if s.MinTopupIDR > 0 {
		return s.MinTopupIDR
	}
	return 10_000
}
func (s *Service) maxIDR() int64 {
	if s.MaxTopupIDR > 0 {
		return s.MaxTopupIDR
	}
	return 10_000_000
}

func orStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
