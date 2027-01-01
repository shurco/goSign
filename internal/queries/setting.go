package queries

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/pkg/logging"
)

// SettingQueries handles global settings database operations
type SettingQueries struct {
	pool *pgxpool.Pool
}

// NewSettingQueries creates a new SettingQueries instance
func NewSettingQueries(pool *pgxpool.Pool) *SettingQueries {
	return &SettingQueries{pool: pool}
}

// GetGlobalSetting retrieves a global setting by key. If a secret in it cannot be read, the secret is
// empty and the error is ErrSecretUnreadable: for most callers there is no setting to work with then.
func (q *SettingQueries) GetGlobalSetting(ctx context.Context, key string) (map[string]any, error) {
	return q.GetGlobalSettingFrom(ctx, q.pool, key)
}

// GetGlobalSettingFrom is GetGlobalSetting through db. A caller in a transaction reads with it, so
// that it does not wait for a second connection of the pool while it holds one.
func (q *SettingQueries) GetGlobalSettingFrom(ctx context.Context, db Querier, key string) (map[string]any, error) {
	var valueJSON []byte
	err := db.QueryRow(ctx, `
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
	return value, openSetting(key, value)
}

// GetAllGlobalSettings retrieves all global settings grouped by category. A secret that cannot be
// read is empty, so that the administrator can open the page and enter it again.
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
		if err := openSetting(key, value); err != nil {
			logging.Log.Warn().Err(err).Send()
		}

		result[key] = value
	}

	return result, rows.Err()
}

// PatchGlobalSetting writes the given fields over a global setting and returns the stored value.
// One statement keeps the other fields, also when two changes come at the same time. A stored
// secret that cannot be read stays in the database and is empty in the returned value.
func (q *SettingQueries) PatchGlobalSetting(ctx context.Context, key string, patch map[string]any, category string) (map[string]any, error) {
	return patchGlobalSetting(ctx, q.pool, key, patch, category)
}

// PatchGlobalSettingIf is PatchGlobalSetting with a check of the saved value, which nobody can
// change until the patch is written. An error of the check is returned as it is, and nothing is
// written. hasSecret is also true for a stored secret that cannot be read, which is empty in saved.
func (q *SettingQueries) PatchGlobalSettingIf(ctx context.Context, key string, patch map[string]any, category string, check func(saved map[string]any, hasSecret bool) error) (map[string]any, error) {
	var value map[string]any
	err := pgx.BeginFunc(ctx, q.pool, func(tx pgx.Tx) error {
		saved, hasSecret, err := lockGlobalSetting(ctx, tx, key, category)
		if err != nil {
			return err
		}
		if err := check(saved, hasSecret); err != nil {
			return err
		}
		value, err = patchGlobalSetting(ctx, tx, key, patch, category)
		return err
	})
	if err != nil {
		return nil, err
	}
	return value, nil
}

// lockGlobalSetting reads a global setting for a change in the same transaction. A missing one
// is created empty, because there is no other row to lock.
func lockGlobalSetting(ctx context.Context, tx pgx.Tx, key, category string) (value map[string]any, hasSecret bool, err error) {
	if _, err := tx.Exec(ctx, `
		INSERT INTO setting (key, value, category) VALUES ($1, '{}', $2)
		ON CONFLICT (key) DO NOTHING
	`, key, category); err != nil {
		return nil, false, fmt.Errorf("failed to create global setting %s: %w", key, err)
	}
	if err := tx.QueryRow(ctx, `SELECT value FROM setting WHERE key = $1 FOR UPDATE`, key).Scan(&value); err != nil {
		return nil, false, fmt.Errorf("failed to lock global setting %s: %w", key, err)
	}
	hasSecret = slices.ContainsFunc(secretFields, func(field string) bool {
		return value[field] != nil && value[field] != ""
	})
	_ = openSetting(key, value) // the patch reports a secret that cannot be read
	return value, hasSecret, nil
}

func patchGlobalSetting(ctx context.Context, db Querier, key string, patch map[string]any, category string) (map[string]any, error) {
	sealed, err := sealSetting(key, patch)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt setting value: %w", err)
	}
	patchJSON, err := json.Marshal(sealed)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal setting value: %w", err)
	}

	var value map[string]any
	err = db.QueryRow(ctx, `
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
	if err := openSetting(key, value); err != nil {
		logging.Log.Warn().Err(err).Send()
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
