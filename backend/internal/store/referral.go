package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ReferralConfig singleton.
type ReferralConfig struct {
	Enabled                bool
	RewardMode             string
	RewardPercent          float64
	RewardFlatIDR          int64
	MinQualifyingTopupIDR  int64
	MaxRewardPerEventIDR   *int64
	MaxRewardPerRefereeIDR *int64
	RefereeSignupBonusIDR  int64
	UpdatedAt              time.Time
}

// GetReferralConfig ...
func (s *Store) GetReferralConfig(ctx context.Context) (*ReferralConfig, error) {
	var c ReferralConfig
	err := s.DB.QueryRow(ctx, `
		SELECT enabled, reward_mode, reward_percent, reward_flat_idr,
		       min_qualifying_topup_idr, max_reward_per_event_idr, max_reward_per_referee_idr,
		       referee_signup_bonus_idr, updated_at
		  FROM referral_config WHERE id = 1
	`).Scan(
		&c.Enabled, &c.RewardMode, &c.RewardPercent, &c.RewardFlatIDR,
		&c.MinQualifyingTopupIDR, &c.MaxRewardPerEventIDR, &c.MaxRewardPerRefereeIDR,
		&c.RefereeSignupBonusIDR, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// UpdateReferralConfig persists a new config.
func (s *Store) UpdateReferralConfig(ctx context.Context, c *ReferralConfig) error {
	_, err := s.DB.Exec(ctx, `
		UPDATE referral_config SET
		  enabled = $1, reward_mode = $2, reward_percent = $3, reward_flat_idr = $4,
		  min_qualifying_topup_idr = $5, max_reward_per_event_idr = $6,
		  max_reward_per_referee_idr = $7, referee_signup_bonus_idr = $8, updated_at = now()
		WHERE id = 1
	`,
		c.Enabled, c.RewardMode, c.RewardPercent, c.RewardFlatIDR,
		c.MinQualifyingTopupIDR, c.MaxRewardPerEventIDR, c.MaxRewardPerRefereeIDR,
		c.RefereeSignupBonusIDR,
	)
	return err
}

// ReferralEvent row.
type ReferralEvent struct {
	ID         uuid.UUID
	ReferrerID uuid.UUID
	RefereeID  uuid.UUID
	EventKind  string
	SourceRef  *string
	RewardIDR  int64
	Status     string
	CreatedAt  time.Time
}

// CreateReferralEventParams ...
type CreateReferralEventParams struct {
	ReferrerID uuid.UUID
	RefereeID  uuid.UUID
	EventKind  string
	SourceRef  string
	RewardIDR  int64
	Meta       map[string]any
}

// CreateReferralEvent inserts a referral event.
func (s *Store) CreateReferralEvent(ctx context.Context, p CreateReferralEventParams) (*ReferralEvent, error) {
	metaJSON, _ := json.Marshal(p.Meta)
	const q = `
		INSERT INTO referral_events
		  (referrer_id, referee_id, event_kind, source_ref, reward_idr, meta)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6)
		RETURNING id, referrer_id, referee_id, event_kind, source_ref, reward_idr, status, created_at
	`
	var e ReferralEvent
	err := s.DB.QueryRow(ctx, q,
		p.ReferrerID, p.RefereeID, p.EventKind, p.SourceRef, p.RewardIDR, metaJSON,
	).Scan(
		&e.ID, &e.ReferrerID, &e.RefereeID, &e.EventKind, &e.SourceRef, &e.RewardIDR, &e.Status, &e.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// HasFirstTopupEvent returns true if a first_topup event already exists for referee.
func (s *Store) HasFirstTopupEvent(ctx context.Context, refereeID uuid.UUID) (bool, error) {
	var n int
	err := s.DB.QueryRow(ctx,
		`SELECT count(*) FROM referral_events WHERE referee_id = $1 AND event_kind = 'first_topup'`,
		refereeID,
	).Scan(&n)
	return n > 0, err
}

// SumPaidRewardForReferee returns total paid reward for one referee.
func (s *Store) SumPaidRewardForReferee(ctx context.Context, refereeID uuid.UUID) (int64, error) {
	var sum int64
	err := s.DB.QueryRow(ctx,
		`SELECT COALESCE(sum(reward_idr), 0) FROM referral_events
		  WHERE referee_id = $1 AND status = 'paid'`,
		refereeID,
	).Scan(&sum)
	return sum, err
}

// ReferralStats summarises a referrer's program.
type ReferralStats struct {
	ReferralCount int
	PaidEvents    int
	RewardTotal   int64
}

// GetReferralStats ...
func (s *Store) GetReferralStats(ctx context.Context, referrerID uuid.UUID) (*ReferralStats, error) {
	var st ReferralStats
	if err := s.DB.QueryRow(ctx,
		`SELECT count(*) FROM users WHERE referred_by = $1`, referrerID,
	).Scan(&st.ReferralCount); err != nil {
		return nil, err
	}
	if err := s.DB.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status = 'paid'),
		       COALESCE(sum(reward_idr) FILTER (WHERE status = 'paid'), 0)
		  FROM referral_events WHERE referrer_id = $1
	`, referrerID).Scan(&st.PaidEvents, &st.RewardTotal); err != nil {
		return nil, err
	}
	return &st, nil
}

// ListReferralEvents returns the user's recent reward events.
func (s *Store) ListReferralEvents(ctx context.Context, referrerID uuid.UUID, limit int) ([]ReferralEvent, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.DB.Query(ctx, `
		SELECT id, referrer_id, referee_id, event_kind, source_ref, reward_idr, status, created_at
		  FROM referral_events
		 WHERE referrer_id = $1
		 ORDER BY created_at DESC
		 LIMIT $2
	`, referrerID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReferralEvent
	for rows.Next() {
		var e ReferralEvent
		if err := rows.Scan(
			&e.ID, &e.ReferrerID, &e.RefereeID, &e.EventKind, &e.SourceRef, &e.RewardIDR, &e.Status, &e.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// RevertReferralEvent flips status to 'reverted' and debits the bonus.
func (s *Store) RevertReferralEvent(ctx context.Context, eventID uuid.UUID) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var e ReferralEvent
	if err := tx.QueryRow(ctx, `
		UPDATE referral_events SET status = 'reverted'
		 WHERE id = $1 AND status = 'paid'
		RETURNING id, referrer_id, referee_id, event_kind, source_ref, reward_idr, status, created_at
	`, eventID).Scan(
		&e.ID, &e.ReferrerID, &e.RefereeID, &e.EventKind, &e.SourceRef, &e.RewardIDR, &e.Status, &e.CreatedAt,
	); err != nil {
		return err
	}
	debit := e.RewardIDR * 1_000_000
	if _, err := tx.Exec(ctx, `
		UPDATE wallets
		   SET bonus_balance = GREATEST(bonus_balance - $2, 0), updated_at = now()
		 WHERE user_id = $1
	`, e.ReferrerID, debit); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO wallet_ledger
		  (user_id, kind, bucket, amount, balance_after, bonus_balance_after, ref_type, ref_id)
		SELECT user_id, 'adjustment', 'bonus', $2,
		       balance, bonus_balance, 'referral_event_revert', $3
		  FROM wallets WHERE user_id = $1
	`, e.ReferrerID, -debit, e.ID.String()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
