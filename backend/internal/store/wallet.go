package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Wallet row.
type Wallet struct {
	UserID       uuid.UUID
	Balance      int64 // micro-IDR (real money)
	BonusBalance int64 // micro-IDR (promo/referral)
	Hold         int64
	UpdatedAt    time.Time
}

// GetWallet reads a wallet row.
func (s *Store) GetWallet(ctx context.Context, userID uuid.UUID) (*Wallet, error) {
	const q = `SELECT user_id, balance, bonus_balance, hold, updated_at FROM wallets WHERE user_id = $1`
	var w Wallet
	err := s.DB.QueryRow(ctx, q, userID).Scan(&w.UserID, &w.Balance, &w.BonusBalance, &w.Hold, &w.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

// LedgerKind enumerates wallet ledger entry kinds (must match the CHECK constraint).
type LedgerKind string

const (
	LedgerTopup              LedgerKind = "topup"
	LedgerUsage              LedgerKind = "usage"
	LedgerRefund             LedgerKind = "refund"
	LedgerAdjustment         LedgerKind = "adjustment"
	LedgerHold               LedgerKind = "hold"
	LedgerRelease            LedgerKind = "release"
	LedgerPromoBonus         LedgerKind = "promo_bonus"
	LedgerSignupCredit       LedgerKind = "signup_credit"
	LedgerReferralCommission LedgerKind = "referral_commission"
	LedgerBonusExpired       LedgerKind = "bonus_expired"
)

// LedgerBucket — which sub-balance was affected.
type LedgerBucket string

const (
	BucketBalance LedgerBucket = "balance"
	BucketBonus   LedgerBucket = "bonus"
)

// AppendLedgerParams ...
type AppendLedgerParams struct {
	UserID            uuid.UUID
	Kind              LedgerKind
	Bucket            LedgerBucket
	Amount            int64 // signed micro-IDR
	BalanceAfter      int64
	BonusBalanceAfter int64
	RefType           string
	RefID             string
	Meta              map[string]any
}

// CreditBalance increases real balance and writes a ledger entry. Used by topup
// webhook handlers and admin adjustments.
func (s *Store) CreditBalance(ctx context.Context, p AppendLedgerParams) error {
	if p.Amount <= 0 {
		return fmt.Errorf("CreditBalance: amount must be positive")
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var bal, bonus int64
	if err := tx.QueryRow(ctx,
		`UPDATE wallets
		    SET balance = balance + $2, updated_at = now()
		  WHERE user_id = $1
		RETURNING balance, bonus_balance`,
		p.UserID, p.Amount,
	).Scan(&bal, &bonus); err != nil {
		return err
	}
	if err := insertLedger(ctx, tx, p, bal, bonus); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CreditBonus increases bonus balance and writes a ledger entry.
func (s *Store) CreditBonus(ctx context.Context, p AppendLedgerParams) error {
	if p.Amount <= 0 {
		return fmt.Errorf("CreditBonus: amount must be positive")
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var bal, bonus int64
	if err := tx.QueryRow(ctx,
		`UPDATE wallets
		    SET bonus_balance = bonus_balance + $2, updated_at = now()
		  WHERE user_id = $1
		RETURNING balance, bonus_balance`,
		p.UserID, p.Amount,
	).Scan(&bal, &bonus); err != nil {
		return err
	}
	p.Bucket = BucketBonus
	if err := insertLedger(ctx, tx, p, bal, bonus); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func insertLedger(ctx context.Context, tx pgx.Tx, p AppendLedgerParams, bal, bonus int64) error {
	const q = `
		INSERT INTO wallet_ledger
		  (user_id, kind, bucket, amount, balance_after, bonus_balance_after, ref_type, ref_id, meta)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`
	_, err := tx.Exec(ctx, q,
		p.UserID, p.Kind, p.Bucket, p.Amount, bal, bonus,
		nullStr(p.RefType), nullStr(p.RefID), p.Meta,
	)
	return err
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// LedgerEntry is one row of `wallet_ledger`.
type LedgerEntry struct {
	ID                int64
	UserID            uuid.UUID
	Kind              string
	Bucket            string
	Amount            int64
	BalanceAfter      int64
	BonusBalanceAfter int64
	RefType           *string
	RefID             *string
	CreatedAt         time.Time
}

// ListLedger returns the most recent ledger entries for a user.
func (s *Store) ListLedger(ctx context.Context, userID uuid.UUID, limit int) ([]LedgerEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	const q = `
		SELECT id, user_id, kind, bucket, amount, balance_after, bonus_balance_after,
		       ref_type, ref_id, created_at
		  FROM wallet_ledger
		 WHERE user_id = $1
		 ORDER BY id DESC
		 LIMIT $2
	`
	rows, err := s.DB.Query(ctx, q, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LedgerEntry
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(
			&e.ID, &e.UserID, &e.Kind, &e.Bucket, &e.Amount,
			&e.BalanceAfter, &e.BonusBalanceAfter, &e.RefType, &e.RefID, &e.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
