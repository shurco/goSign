package queries

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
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
func (r *APIKeyRepository) GetByKeyHash(keyHash string) (*models.APIKey, error) {
	const query = `
		SELECT k.id, k.name, k.key_hash, k.organization_id, k.enabled, k.last_used_at, k.expires_at, k.created_at, k.updated_at
		FROM api_key k
		JOIN organization o ON o.id = k.organization_id AND o.archived_at IS NULL
		WHERE k.key_hash = $1
	`
	var apiKey models.APIKey
	err := r.pool.QueryRow(context.Background(), query, keyHash).Scan(
		&apiKey.ID,
		&apiKey.Name,
		&apiKey.KeyHash,
		&apiKey.AccountID,
		&apiKey.Enabled,
		&apiKey.LastUsedAt,
		&apiKey.ExpiresAt,
		&apiKey.CreatedAt,
		&apiKey.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &apiKey, nil
}

// UpdateLastUsed updates last used timestamp; returns pgx.ErrNoRows if key not found.
func (r *APIKeyRepository) UpdateLastUsed(keyID string, lastUsed time.Time) error {
	const query = `UPDATE api_key SET last_used_at = $1 WHERE id = $2`
	tag, err := r.pool.Exec(context.Background(), query, lastUsed, keyID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// Create inserts a new API key and populates its ID from RETURNING.
func (r *APIKeyRepository) Create(apiKey *models.APIKey) error {
	const query = `
		INSERT INTO api_key (name, key_hash, organization_id, enabled, expires_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id
	`
	return r.pool.QueryRow(
		context.Background(),
		query,
		apiKey.Name,
		apiKey.KeyHash,
		apiKey.AccountID,
		apiKey.Enabled,
		apiKey.ExpiresAt,
		apiKey.CreatedAt,
		apiKey.UpdatedAt,
	).Scan(&apiKey.ID)
}

// SetEnabled enables or disables a key of the account; returns pgx.ErrNoRows if the account has no such key.
func (r *APIKeyRepository) SetEnabled(keyID, accountID string, enabled bool) error {
	const query = `UPDATE api_key SET enabled = $3, updated_at = $4 WHERE id = $1 AND organization_id = $2`
	tag, err := r.pool.Exec(context.Background(), query, keyID, accountID, enabled, time.Now())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// Delete removes a key of the account; returns pgx.ErrNoRows if the account has no such key.
func (r *APIKeyRepository) Delete(keyID, accountID string) error {
	const query = `DELETE FROM api_key WHERE id = $1 AND organization_id = $2`
	tag, err := r.pool.Exec(context.Background(), query, keyID, accountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ListByAccount returns all API keys for an account ordered by creation date.
func (r *APIKeyRepository) ListByAccount(accountID string) ([]*models.APIKey, error) {
	const query = `
		SELECT id, name, key_hash, organization_id, enabled, last_used_at, expires_at, created_at, updated_at
		FROM api_key
		WHERE organization_id = $1
		ORDER BY created_at DESC
	`
	rows, err := r.pool.Query(context.Background(), query, accountID)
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
			&key.AccountID,
			&key.Enabled,
			&key.LastUsedAt,
			&key.ExpiresAt,
			&key.CreatedAt,
			&key.UpdatedAt,
		); err != nil {
			return nil, err
		}
		keys = append(keys, &key)
	}
	return keys, rows.Err()
}
