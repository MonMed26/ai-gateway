// Package referral implements the reward engine.
//
// Three modes (configurable per AGENTS.md, default first_topup_percent):
//
//   - flat_on_signup       : referrer earns reward_flat_idr the moment a referee
//                            registers via the referrer's link.
//   - first_topup_percent  : referrer earns reward_percent% of the referee's
//                            first qualifying topup (min_qualifying_topup_idr).
//   - lifetime_spend_percent: percent of every charge the referee incurs
//                            (executed by the gateway when reconciling, NOT yet
//                            wired in M6 — left for an hourly cron later).
package referral

import (
	"context"
	"log/slog"
	"math"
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

// OnSignup is called after a user is created via /api/auth/register or oauth.
// It awards either a flat_on_signup reward to the referrer (if applicable)
// and the optional referee_signup_bonus_idr to the new user.
func (s *Service) OnSignup(ctx context.Context, lg *slog.Logger, refereeID uuid.UUID) {
	cfg, err := s.Store.GetReferralConfig(ctx)
	if err != nil || cfg == nil || !cfg.Enabled {
		return
	}
	referee, err := s.Store.GetUserByID(ctx, refereeID)
	if err != nil || referee == nil || referee.ReferredBy == nil {
		return
	}

	// Referee signup bonus (always credited, regardless of reward_mode).
	if cfg.RefereeSignupBonusIDR > 0 {
		_ = s.Store.CreditBonus(ctx, store.AppendLedgerParams{
			UserID:  refereeID,
			Kind:    store.LedgerSignupCredit,
			Bucket:  store.BucketBonus,
			Amount:  cfg.RefereeSignupBonusIDR * 1_000_000,
			RefType: "referral_signup",
			RefID:   refereeID.String(),
			Meta:    map[string]any{"referrer_id": referee.ReferredBy.String()},
		})
	}

	if cfg.RewardMode != "flat_on_signup" {
		return
	}
	reward := cfg.RewardFlatIDR
	if cfg.MaxRewardPerEventIDR != nil && *cfg.MaxRewardPerEventIDR > 0 && reward > *cfg.MaxRewardPerEventIDR {
		reward = *cfg.MaxRewardPerEventIDR
	}
	if reward <= 0 {
		return
	}
	if err := s.payReferrer(ctx, *referee.ReferredBy, refereeID, "signup", refereeID.String(), reward, cfg); err != nil && lg != nil {
		lg.Warn("referral signup reward failed", "error", err)
	}
}

// OnFirstTopup is called from the topup HandlePaid handler after wallet was credited.
// Awards a first_topup_percent reward exactly once per referee.
func (s *Service) OnFirstTopup(ctx context.Context, lg *slog.Logger, refereeID uuid.UUID, topupAmountIDR int64, topupID uuid.UUID) {
	cfg, err := s.Store.GetReferralConfig(ctx)
	if err != nil || cfg == nil || !cfg.Enabled || cfg.RewardMode != "first_topup_percent" {
		return
	}
	if topupAmountIDR < cfg.MinQualifyingTopupIDR {
		return
	}
	referee, err := s.Store.GetUserByID(ctx, refereeID)
	if err != nil || referee == nil || referee.ReferredBy == nil {
		return
	}
	already, err := s.Store.HasFirstTopupEvent(ctx, refereeID)
	if err != nil || already {
		return
	}
	reward := int64(math.Round(float64(topupAmountIDR) * cfg.RewardPercent / 100.0))
	if cfg.MaxRewardPerEventIDR != nil && *cfg.MaxRewardPerEventIDR > 0 && reward > *cfg.MaxRewardPerEventIDR {
		reward = *cfg.MaxRewardPerEventIDR
	}
	if reward <= 0 {
		return
	}
	if err := s.payReferrer(ctx, *referee.ReferredBy, refereeID, "first_topup", topupID.String(), reward, cfg); err != nil && lg != nil {
		lg.Warn("referral first_topup reward failed", "error", err)
	}
}

// payReferrer applies cap-per-referee, inserts a referral_event, and credits the
// referrer's bonus_balance.
func (s *Service) payReferrer(
	ctx context.Context,
	referrerID, refereeID uuid.UUID,
	kind, sourceRef string,
	reward int64,
	cfg *store.ReferralConfig,
) error {
	if cfg.MaxRewardPerRefereeIDR != nil && *cfg.MaxRewardPerRefereeIDR > 0 {
		paid, err := s.Store.SumPaidRewardForReferee(ctx, refereeID)
		if err != nil {
			return err
		}
		room := *cfg.MaxRewardPerRefereeIDR - paid
		if room <= 0 {
			return nil
		}
		if reward > room {
			reward = room
		}
	}
	// Anti-self-referral guard.
	if referrerID == refereeID {
		return nil
	}
	if _, err := s.Store.CreateReferralEvent(ctx, store.CreateReferralEventParams{
		ReferrerID: referrerID,
		RefereeID:  refereeID,
		EventKind:  kind,
		SourceRef:  sourceRef,
		RewardIDR:  reward,
	}); err != nil {
		return err
	}
	return s.Store.CreditBonus(ctx, store.AppendLedgerParams{
		UserID:  referrerID,
		Kind:    store.LedgerReferralCommission,
		Bucket:  store.BucketBonus,
		Amount:  reward * 1_000_000,
		RefType: "referral_event",
		RefID:   refereeID.String(),
		Meta:    map[string]any{"event_kind": kind, "source": sourceRef},
	})
}
