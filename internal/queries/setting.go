package queries

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SettingQueries handles global settings database operations
type SettingQueries struct {
	pool *pgxpool.Pool
}

// NewSettingQueries creates a new SettingQueries instance
func NewSettingQueries(pool *pgxpool.Pool) *SettingQueries {
	return &SettingQueries{pool: pool}
}

// GetGlobalSetting retrieves a global setting by key
func (q *SettingQueries) GetGlobalSetting(ctx context.Context, key string) (map[string]any, error) {
	var valueJSON []byte
	err := q.pool.QueryRow(ctx, `
		SELECT COALESCE(value, '{}'::jsonb)
		FROM setting
		WHERE key = $1
	`, key).Scan(&valueJSON)
	if err != nil {
		return nil, fmt.Errorf("failed to get global setting %s: %w", key, err)
	}

	var value map[string]any
	if err := json.Unmarshal(valueJSON, &value); err != nil {
		return nil, fmt.Errorf("failed to unmarshal setting value: %w", err)
	}

	return value, nil
}

// GetAllGlobalSettings retrieves all global settings grouped by category
func (q *SettingQueries) GetAllGlobalSettings(ctx context.Context) (map[string]map[string]any, error) {
	rows, err := q.pool.Query(ctx, `
		SELECT key, value, category
		FROM setting
		ORDER BY category, key
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to get global settings: %w", err)
	}
	defer rows.Close()

	result := make(map[string]map[string]any)
	for rows.Next() {
		var key, category string
		var valueJSON []byte

		if err := rows.Scan(&key, &valueJSON, &category); err != nil {
			return nil, fmt.Errorf("failed to scan setting: %w", err)
		}

		var value map[string]any
		if err := json.Unmarshal(valueJSON, &value); err != nil {
			return nil, fmt.Errorf("failed to unmarshal setting value: %w", err)
		}

		result[key] = value
	}

	return result, rows.Err()
}

// PatchGlobalSetting writes the given fields over a global setting and returns the stored value.
// One statement keeps the other fields, also when two changes come at the same time.
func (q *SettingQueries) PatchGlobalSetting(ctx context.Context, key string, patch map[string]any, category string) (map[string]any, error) {
	patchJSON, err := json.Marshal(patch)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal setting value: %w", err)
	}

	var value map[string]any
	err = q.pool.QueryRow(ctx, `
		INSERT INTO setting (key, value, category, updated_at)
		VALUES ($1, $2::jsonb, $3, NOW())
		ON CONFLICT (key) DO UPDATE SET
			value = setting.value || EXCLUDED.value,
			category = EXCLUDED.category,
			updated_at = NOW()
		WHERE jsonb_typeof(setting.value) = 'object'
		RETURNING value
	`, key, patchJSON, category).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("global setting %s is not a JSON object", key)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to save global setting: %w", err)
	}
	return value, nil
}

// DeleteGeolocationLicenseKey removes the MaxMind license key from the global settings
func (q *SettingQueries) DeleteGeolocationLicenseKey(ctx context.Context) error {
	_, err := q.pool.Exec(ctx, `UPDATE setting SET value = value - 'maxmind_license_key' WHERE key = 'geolocation'`)
	if err != nil {
		return fmt.Errorf("failed to delete geolocation license key: %w", err)
	}
	return nil
}
