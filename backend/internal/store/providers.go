package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Provider row.
type Provider struct {
	ID         uuid.UUID
	Code       string
	Name       string
	BaseURL    string
	APIKeyEnc  []byte
	Enabled    bool
	Priority   int
	CreatedAt  time.Time
}

// Model row (with provider info inlined).
type Model struct {
	ID                 uuid.UUID
	ProviderID         uuid.UUID
	ProviderCode       string
	ProviderBaseURL    string
	ProviderAPIKeyEnc  []byte
	UpstreamID         string
	DisplayID          string
	Family             *string
	ContextWindow      *int
	MaxOutput          *int
	PriceInUSDPer1M    float64
	PriceOutUSDPer1M   float64
	PricePerCallUSD    float64
	Enabled            bool
}

// PricingConfig singleton.
type PricingConfig struct {
	MarkupPercent float64
	UsdToIDR      float64
	MinTopupIDR   int64
	MaxTopupIDR   int64
	UpdatedAt     time.Time
}

// GetPricingConfig ...
func (s *Store) GetPricingConfig(ctx context.Context) (*PricingConfig, error) {
	var p PricingConfig
	err := s.DB.QueryRow(ctx,
		`SELECT markup_percent, usd_to_idr, min_topup_idr, max_topup_idr, updated_at
		   FROM pricing_config WHERE id = 1`,
	).Scan(&p.MarkupPercent, &p.UsdToIDR, &p.MinTopupIDR, &p.MaxTopupIDR, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// UpsertProvider upserts by code and returns the row.
type UpsertProviderParams struct {
	Code      string
	Name      string
	BaseURL   string
	APIKeyEnc []byte
	Enabled   bool
	Priority  int
}

// UpsertProvider ...
func (s *Store) UpsertProvider(ctx context.Context, p UpsertProviderParams) (*Provider, error) {
	const q = `
		INSERT INTO providers (code, name, base_url, api_key_enc, enabled, priority)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (code) DO UPDATE
		   SET name = EXCLUDED.name,
		       base_url = EXCLUDED.base_url,
		       api_key_enc = COALESCE(EXCLUDED.api_key_enc, providers.api_key_enc),
		       enabled = EXCLUDED.enabled,
		       priority = EXCLUDED.priority
		RETURNING id, code, name, base_url, api_key_enc, enabled, priority, created_at
	`
	var pr Provider
	err := s.DB.QueryRow(ctx, q, p.Code, p.Name, p.BaseURL, p.APIKeyEnc, p.Enabled, p.Priority).Scan(
		&pr.ID, &pr.Code, &pr.Name, &pr.BaseURL, &pr.APIKeyEnc, &pr.Enabled, &pr.Priority, &pr.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &pr, nil
}

// UpsertModelParams ...
type UpsertModelParams struct {
	ProviderID         uuid.UUID
	UpstreamID         string
	DisplayID          string
	Family             string
	ContextWindow      int
	MaxOutput          int
	PriceInUSDPer1M    float64
	PriceOutUSDPer1M   float64
	PricePerCallUSD    float64
	Enabled            bool
}

// UpsertModel inserts or updates a model row, then ensures a model_route exists.
func (s *Store) UpsertModel(ctx context.Context, p UpsertModelParams) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const q = `
		INSERT INTO models
		  (provider_id, upstream_id, display_id, family, context_window, max_output,
		   price_in_usd_per_1m, price_out_usd_per_1m, price_per_call_usd, enabled)
		VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, 0), NULLIF($6, 0), $7, $8, $9, $10)
		ON CONFLICT (provider_id, upstream_id) DO UPDATE
		   SET display_id            = EXCLUDED.display_id,
		       family                = EXCLUDED.family,
		       context_window        = EXCLUDED.context_window,
		       max_output            = EXCLUDED.max_output,
		       price_in_usd_per_1m   = EXCLUDED.price_in_usd_per_1m,
		       price_out_usd_per_1m  = EXCLUDED.price_out_usd_per_1m,
		       price_per_call_usd    = EXCLUDED.price_per_call_usd,
		       enabled               = EXCLUDED.enabled,
		       updated_at            = now()
		RETURNING id
	`
	var modelID uuid.UUID
	if err := tx.QueryRow(ctx, q,
		p.ProviderID, p.UpstreamID, p.DisplayID, p.Family, p.ContextWindow, p.MaxOutput,
		p.PriceInUSDPer1M, p.PriceOutUSDPer1M, p.PricePerCallUSD, p.Enabled,
	).Scan(&modelID); err != nil {
		return err
	}

	// Ensure a default route exists for the display_id.
	if _, err := tx.Exec(ctx, `
		INSERT INTO model_routes (display_id, model_id) VALUES ($1, $2)
		ON CONFLICT (display_id, model_id) DO NOTHING
	`, p.DisplayID, modelID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// FindModelForDisplayID picks the highest-priority enabled model row for a display id.
// Returns nil, nil if none found.
func (s *Store) FindModelForDisplayID(ctx context.Context, displayID string) (*Model, error) {
	const q = `
		SELECT m.id, m.provider_id, p.code, p.base_url, p.api_key_enc,
		       m.upstream_id, m.display_id, m.family, m.context_window, m.max_output,
		       m.price_in_usd_per_1m, m.price_out_usd_per_1m, m.price_per_call_usd, m.enabled
		  FROM model_routes r
		  JOIN models m ON m.id = r.model_id
		  JOIN providers p ON p.id = m.provider_id
		 WHERE r.display_id = $1
		   AND r.enabled    = true
		   AND m.enabled    = true
		   AND p.enabled    = true
		 ORDER BY r.priority ASC, m.created_at ASC
		 LIMIT 1
	`
	var m Model
	err := s.DB.QueryRow(ctx, q, displayID).Scan(
		&m.ID, &m.ProviderID, &m.ProviderCode, &m.ProviderBaseURL, &m.ProviderAPIKeyEnc,
		&m.UpstreamID, &m.DisplayID, &m.Family, &m.ContextWindow, &m.MaxOutput,
		&m.PriceInUSDPer1M, &m.PriceOutUSDPer1M, &m.PricePerCallUSD, &m.Enabled,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// ListModels returns the public model catalogue.
func (s *Store) ListModels(ctx context.Context) ([]Model, error) {
	const q = `
		SELECT m.id, m.provider_id, p.code, p.base_url, ''::bytea,
		       m.upstream_id, m.display_id, m.family, m.context_window, m.max_output,
		       m.price_in_usd_per_1m, m.price_out_usd_per_1m, m.price_per_call_usd, m.enabled
		  FROM models m JOIN providers p ON p.id = m.provider_id
		 WHERE m.enabled = true AND p.enabled = true
		 ORDER BY m.display_id ASC
	`
	rows, err := s.DB.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Model
	for rows.Next() {
		var m Model
		if err := rows.Scan(
			&m.ID, &m.ProviderID, &m.ProviderCode, &m.ProviderBaseURL, &m.ProviderAPIKeyEnc,
			&m.UpstreamID, &m.DisplayID, &m.Family, &m.ContextWindow, &m.MaxOutput,
			&m.PriceInUSDPer1M, &m.PriceOutUSDPer1M, &m.PricePerCallUSD, &m.Enabled,
		); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
