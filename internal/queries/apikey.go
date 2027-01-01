package queries

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
)

// APIKeyRepository implements API key storage operations
type APIKeyRepository struct {
	pool *pgxpool.Pool
}

// NewAPIKeyRepository creates new API key repository
func NewAPIKeyRepository(pool *pgxpool.Pool) *APIKeyRepository {
	return &APIKeyRepository{pool: pool}
}

// GetByKeyHash retrieves API key by hash; returns pgx.ErrNoRows if key not found
// or its organization is archived.
func (r *APIKeyRepository) GetByKeyHash(ctx context.Context, keyHash string) (*models.APIKey, error) {
	const query = `
		SELECT k.id, k.name, k.key_hash, k.organization_id, k.enabled, k.last_used_at, k.expires_at, k.created_at, k.updated_at, k.role, k.hint
		FROM api_key k
		JOIN organization o ON o.id = k.organization_id AND o.archived_at IS NULL
		WHERE k.key_hash = $1
	`
	var apiKey models.APIKey
	err := r.pool.QueryRow(ctx, query, keyHash).Scan(
		&apiKey.ID,
		&apiKey.Name,
		&apiKey.KeyHash,
		&apiKey.OrganizationID,
		&apiKey.Enabled,
		&apiKey.LastUsedAt,
		&apiKey.ExpiresAt,
		&apiKey.CreatedAt,
		&apiKey.UpdatedAt,
		&apiKey.Role,
		&apiKey.Hint,
	)
	if err != nil {
		return nil, err
	}
	return &apiKey, nil
}

// UpdateLastUsed updates last used timestamp; returns pgx.ErrNoRows if the organization has no such key.
func (r *APIKeyRepository) UpdateLastUsed(ctx context.Context, orgID, keyID string, lastUsed time.Time) error {
	return changeOne(ctx, r.pool, `UPDATE api_key SET last_used_at = $3 WHERE id = $1 AND organization_id = $2`, keyID, orgID, lastUsed)
}

// Create inserts a new API key of the organization and fills its ID and organization.
func (r *APIKeyRepository) Create(ctx context.Context, orgID string, apiKey *models.APIKey) error {
	const query = `
		INSERT INTO api_key (name, key_hash, organization_id, enabled, expires_at, created_at, updated_at, role, hint)
		VALUES ($1, $2, $3, $4, $5::timestamptz AT TIME ZONE 'UTC', $6, $7, COALESCE(NULLIF($8, ''), 'viewer'), $9)
		RETURNING id, organization_id, role
	`
	return r.pool.QueryRow(
		ctx,
		query,
		apiKey.Name,
		apiKey.KeyHash,
		orgID,
		apiKey.Enabled,
		apiKey.ExpiresAt,
		apiKey.CreatedAt,
		apiKey.UpdatedAt,
		apiKey.Role,
		apiKey.Hint,
	).Scan(&apiKey.ID, &apiKey.OrganizationID, &apiKey.Role)
}

// SetEnabled enables or disables a key; returns pgx.ErrNoRows if the organization has no such key.
func (r *APIKeyRepository) SetEnabled(ctx context.Context, orgID, keyID string, enabled bool) error {
	const query = `UPDATE api_key SET enabled = $3, updated_at = $4 WHERE id = $1 AND organization_id = $2`
	return changeOne(ctx, r.pool, query, keyID, orgID, enabled, time.Now())
}

// Delete removes a key; returns pgx.ErrNoRows if the organization has no such key.
func (r *APIKeyRepository) Delete(ctx context.Context, orgID, keyID string) error {
	return changeOne(ctx, r.pool, `DELETE FROM api_key WHERE id = $1 AND organization_id = $2`, keyID, orgID)
}

// List returns all API keys of the organization ordered by creation date.
func (r *APIKeyRepository) List(ctx context.Context, orgID string) ([]*models.APIKey, error) {
	const query = `
		SELECT id, name, key_hash, organization_id, enabled, last_used_at, expires_at, created_at, updated_at, role, hint
		FROM api_key
		WHERE organization_id = $1
		ORDER BY created_at DESC
	`
	rows, err := r.pool.Query(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keys []*models.APIKey
	for rows.Next() {
		var key models.APIKey
		if err := rows.Scan(
			&key.ID,
			&key.Name,
			&key.KeyHash,
			&key.OrganizationID,
			&key.Enabled,
			&key.LastUsedAt,
			&key.ExpiresAt,
			&key.CreatedAt,
			&key.UpdatedAt,
			&key.Role,
			&key.Hint,
		); err != nil {
			return nil, err
		}
		keys = append(keys, &key)
	}
	return keys, rows.Err()
}
