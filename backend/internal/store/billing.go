package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"
)

// HoldResult details the split between balance buckets.
type HoldResult struct {
	HoldTotal int64 // total micro-IDR placed on hold
	FromBonus int64 // micro-IDR taken from bonus_balance
	FromReal  int64 // micro-IDR taken from balance
	NewBal    int64
	NewBonus  int64
	NewHold   int64
}

// ReserveHold atomically debits bonus_balance first and balance for the
// remainder, increases hold by the total, all in a single SQL UPDATE.
//
// Returns ErrInsufficientFunds if the user can't cover the requested hold.
var ErrInsufficientFunds = errors.New("insufficient funds")

// ReserveHold ...
func (s *Store) ReserveHold(ctx context.Context, userID uuid.UUID, amount int64) (*HoldResult, error) {
	if amount <= 0 {
		return nil, fmt.Errorf("hold amount must be positive")
	}
	const q = `
		WITH cur AS (
		  SELECT bonus_balance, balance FROM wallets WHERE user_id = $1 FOR UPDATE
		),
		calc AS (
		  SELECT LEAST(bonus_balance, $2::bigint) AS from_bonus,
		         GREATEST($2::bigint - bonus_balance, 0) AS from_real,
		         bonus_balance, balance
		    FROM cur
		)
		UPDATE wallets w
		   SET bonus_balance = w.bonus_balance - calc.from_bonus,
		       balance       = w.balance       - calc.from_real,
		       hold          = w.hold + $2,
		       updated_at    = now()
		  FROM calc
		 WHERE w.user_id = $1
		   AND (calc.bonus_balance + calc.balance) >= $2
		RETURNING calc.from_bonus, calc.from_real, w.balance, w.bonus_balance, w.hold
	`
	var r HoldResult
	r.HoldTotal = amount
	if err := s.DB.QueryRow(ctx, q, userID, amount).Scan(
		&r.FromBonus, &r.FromReal, &r.NewBal, &r.NewBonus, &r.NewHold,
	); err != nil {
		// pgx returns ErrNoRows if the WHERE clause failed.
		return nil, ErrInsufficientFunds
	}
	return &r, nil
}

// ReconcileHoldParams ...
type ReconcileHoldParams struct {
	UserID    uuid.UUID
	Hold      *HoldResult
	RealCost  int64 // actual micro-IDR cost
	RefType   string
	RefID     string
	Meta      map[string]any
}

// ReconcileHold settles a previous hold against the actual usage cost.
// The settlement allocates the cost first to the bucket the hold came from
// (bonus first), then refunds the remainder back to the original buckets in
// reverse order (refund to balance first, then to bonus).
func (s *Store) ReconcileHold(ctx context.Context, p ReconcileHoldParams) error {
	if p.Hold == nil {
		return errors.New("nil hold")
	}
	cost := p.RealCost
	if cost < 0 {
		cost = 0
	}
	if cost > p.Hold.HoldTotal {
		// over-spent the hold. Settle entire hold (bonus then real), no refund.
		cost = p.Hold.HoldTotal
	}

	// Allocate cost: take from "bonus held" first.
	var costFromBonus, costFromReal int64
	if cost <= p.Hold.FromBonus {
		costFromBonus = cost
		costFromReal = 0
	} else {
		costFromBonus = p.Hold.FromBonus
		costFromReal = cost - p.Hold.FromBonus
	}
	refundReal := p.Hold.FromReal - costFromReal
	refundBonus := p.Hold.FromBonus - costFromBonus

	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var bal, bonus int64
	if err := tx.QueryRow(ctx, `
		UPDATE wallets
		   SET hold          = hold - $2,
		       balance       = balance + $3,
		       bonus_balance = bonus_balance + $4,
		       updated_at    = now()
		 WHERE user_id = $1
		RETURNING balance, bonus_balance
	`, p.UserID, p.Hold.HoldTotal, refundReal, refundBonus).Scan(&bal, &bonus); err != nil {
		return err
	}

	metaJSON, _ := json.Marshal(p.Meta)
	// One ledger row per bucket actually charged (skip zero amounts).
	if costFromBonus > 0 {
		if _, err := tx.Exec(ctx, `
			INSERT INTO wallet_ledger
			  (user_id, kind, bucket, amount, balance_after, bonus_balance_after, ref_type, ref_id, meta)
			VALUES ($1, 'usage', 'bonus', $2, $3, $4, $5, $6, $7)
		`, p.UserID, -costFromBonus, bal, bonus, p.RefType, p.RefID, metaJSON); err != nil {
			return err
		}
	}
	if costFromReal > 0 {
		if _, err := tx.Exec(ctx, `
			INSERT INTO wallet_ledger
			  (user_id, kind, bucket, amount, balance_after, bonus_balance_after, ref_type, ref_id, meta)
			VALUES ($1, 'usage', 'balance', $2, $3, $4, $5, $6, $7)
		`, p.UserID, -costFromReal, bal, bonus, p.RefType, p.RefID, metaJSON); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ReleaseHold returns the entire hold back to the user (no usage occurred).
func (s *Store) ReleaseHold(ctx context.Context, userID uuid.UUID, hold *HoldResult) error {
	if hold == nil {
		return nil
	}
	_, err := s.DB.Exec(ctx, `
		UPDATE wallets
		   SET hold          = hold - $2,
		       balance       = balance + $3,
		       bonus_balance = bonus_balance + $4,
		       updated_at    = now()
		 WHERE user_id = $1
	`, userID, hold.HoldTotal, hold.FromReal, hold.FromBonus)
	return err
}

// ----- usage logs -----

// InsertUsageLogParams ...
type InsertUsageLogParams struct {
	UserID           uuid.UUID
	APIKeyID         *uuid.UUID
	RequestID        string
	Endpoint         string
	ModelDisplayID   string
	ProviderCode     string
	UpstreamModelID  string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	CostUpstreamUSD  float64
	CostUserIDR      int64
	StatusCode       int
	ErrorCode        string
	DurationMs       int
	TTFTMs           *int
	IsStream         bool
	IP               *netip.Addr
	UserAgent        string
	Meta             map[string]any
}

// InsertUsageLog ...
func (s *Store) InsertUsageLog(ctx context.Context, p InsertUsageLogParams) error {
	metaJSON, _ := json.Marshal(p.Meta)
	const q = `
		INSERT INTO usage_logs
		  (user_id, api_key_id, request_id, endpoint, model_display_id,
		   provider_code, upstream_model_id, prompt_tokens, completion_tokens, total_tokens,
		   cost_upstream_usd, cost_user_idr, status_code, error_code, duration_ms,
		   ttft_ms, is_stream, ip, user_agent, meta)
		VALUES ($1, $2, $3, $4, $5,
		        $6, $7, $8, $9, $10,
		        $11, $12, $13, NULLIF($14, ''), $15,
		        $16, $17, NULLIF($18, '')::inet, NULLIF($19, ''), $20)
		ON CONFLICT (request_id) DO NOTHING
	`
	ipStr := ""
	if p.IP != nil && p.IP.IsValid() {
		ipStr = p.IP.String()
	}
	_, err := s.DB.Exec(ctx, q,
		p.UserID, p.APIKeyID, p.RequestID, p.Endpoint, p.ModelDisplayID,
		p.ProviderCode, p.UpstreamModelID, p.PromptTokens, p.CompletionTokens, p.TotalTokens,
		p.CostUpstreamUSD, p.CostUserIDR, p.StatusCode, p.ErrorCode, p.DurationMs,
		p.TTFTMs, p.IsStream, ipStr, p.UserAgent, metaJSON,
	)
	return err
}

// UsageRollup represents an aggregate over a date range.
type UsageRollup struct {
	ReqCount    int64
	InTokens    int64
	OutTokens   int64
	CostMicro   int64
}

// GetUsageRollup aggregates a user's usage over the last `since`.
func (s *Store) GetUsageRollup(ctx context.Context, userID uuid.UUID, since time.Time) (*UsageRollup, error) {
	var r UsageRollup
	err := s.DB.QueryRow(ctx, `
		SELECT count(*),
		       COALESCE(sum(prompt_tokens), 0),
		       COALESCE(sum(completion_tokens), 0),
		       COALESCE(sum(cost_user_idr), 0)
		  FROM usage_logs
		 WHERE user_id = $1 AND created_at >= $2
	`, userID, since).Scan(&r.ReqCount, &r.InTokens, &r.OutTokens, &r.CostMicro)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// UsageLog row.
type UsageLog struct {
	ID               int64
	RequestID        string
	Endpoint         string
	ModelDisplayID   string
	ProviderCode     string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	CostUserIDR      int64
	StatusCode       int
	DurationMs       int
	IsStream         bool
	CreatedAt        time.Time
}

// ListUsageLogs returns the user's recent request logs.
func (s *Store) ListUsageLogs(ctx context.Context, userID uuid.UUID, limit int) ([]UsageLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.DB.Query(ctx, `
		SELECT id, request_id, endpoint, model_display_id, provider_code,
		       prompt_tokens, completion_tokens, total_tokens, cost_user_idr,
		       status_code, duration_ms, is_stream, created_at
		  FROM usage_logs WHERE user_id = $1 ORDER BY id DESC LIMIT $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UsageLog
	for rows.Next() {
		var u UsageLog
		if err := rows.Scan(
			&u.ID, &u.RequestID, &u.Endpoint, &u.ModelDisplayID, &u.ProviderCode,
			&u.PromptTokens, &u.CompletionTokens, &u.TotalTokens, &u.CostUserIDR,
			&u.StatusCode, &u.DurationMs, &u.IsStream, &u.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
