package queries

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BrandQueries handles the branding of organizations
type BrandQueries struct {
	pool *pgxpool.Pool
}

// NewBrandQueries creates a new BrandQueries instance
func NewBrandQueries(pool *pgxpool.Pool) *BrandQueries {
	return &BrandQueries{pool: pool}
}

// GetBrand returns the branding of the organization, nil if it has none
func (q *BrandQueries) GetBrand(ctx context.Context, orgID string) (map[string]any, error) {
	var settings map[string]any
	err := q.pool.QueryRow(ctx, `SELECT settings FROM brand WHERE organization_id = $1`, orgID).Scan(&settings)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("failed to get brand: %w", err)
	}
	return settings, nil
}

// PatchBrand writes the given keys over the branding of the organization and returns the result
func (q *BrandQueries) PatchBrand(ctx context.Context, orgID string, patch map[string]any) (map[string]any, error) {
	if patch == nil {
		patch = map[string]any{} // JSON null would turn the stored object into an array
	}
	patchJSON, err := json.Marshal(patch)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal brand: %w", err)
	}

	var settings map[string]any
	err = q.pool.QueryRow(ctx, `
		INSERT INTO brand (organization_id, settings)
		VALUES ($1, $2::jsonb)
		ON CONFLICT (organization_id) DO UPDATE SET settings = brand.settings || EXCLUDED.settings
		RETURNING settings
	`, orgID, patchJSON).Scan(&settings)
	if err != nil {
		return nil, fmt.Errorf("failed to save brand: %w", err)
	}
	return settings, nil
}
