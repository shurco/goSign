package queries

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/secrets"
)

// secretFields are the fields of global settings that the database keeps encrypted.
var secretFields = []string{"smtp_pass", "twilio_auth_token", "secret_access_key", "maxmind_license_key", "tsa_password", "client_secret"}

// secretKeyCheck is the setting that shows whether the key is the one of the first start.
const secretKeyCheck = "secret_key_check"

// unreadableHelp is the section of the README for a secret that cannot be read. A user cannot enter
// a 2FA secret again, so the way out is there and not in the error.
const unreadableHelp = `see "Secrets that cannot be read" in README.md`

// ErrSecretUnreadable means that a stored secret is not encrypted or was encrypted with another key.
var ErrSecretUnreadable = errors.New("queries: the secret cannot be read")

// CheckSecretKey tells whether the database was encrypted with the key of this process, so that a
// wrong one is found before anything is written with it. The first process that starts stores the
// check record, the others compare.
func CheckSecretKey(ctx context.Context, pool *pgxpool.Pool) error {
	check, err := secrets.Encrypt([]byte(secretKeyCheck))
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO setting (key, value, category) VALUES ($1, jsonb_build_object('value', $2::text), 'system')
		ON CONFLICT (key) DO NOTHING
	`, secretKeyCheck, check); err != nil {
		return fmt.Errorf("queries: store the check of the secret key: %w", err)
	}

	var stored string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(value->>'value', '') FROM setting WHERE key = $1`, secretKeyCheck).Scan(&stored); err != nil {
		return fmt.Errorf("queries: read the check of the secret key: %w", err)
	}
	if _, err := secrets.Decrypt(stored); err != nil {
		return fmt.Errorf("FIRMISTO_SECRET_KEY is not the key that this database was first started with. Set that key. If it is lost, %s", unreadableHelp)
	}
	return nil
}

// DatabaseMark returns a value that only this database has: the check record of the secret key, which
// has a random nonce and is written at the first start.
func (q *UserQueries) DatabaseMark(ctx context.Context) ([]byte, error) {
	var mark string
	if err := q.pool.QueryRow(ctx, `SELECT value->>'value' FROM setting WHERE key = $1`, secretKeyCheck).Scan(&mark); err != nil {
		return nil, fmt.Errorf("queries: read the mark of the database: %w", err)
	}
	return []byte(mark), nil
}

// sealSecret returns what the database keeps of a secret. An empty one stays empty.
func sealSecret(secret string) (string, error) {
	if secret == "" {
		return "", nil
	}
	return secrets.Encrypt([]byte(secret))
}

// openSecret is the reverse of sealSecret. The error names the place of the secret, not its value.
func openSecret(table, record, stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	secret, err := secrets.Decrypt(stored)
	if err != nil {
		return "", fmt.Errorf("%w: table %s, record %s, %s: %w", ErrSecretUnreadable, table, record, unreadableHelp, err)
	}
	return string(secret), nil
}

// sealSetting returns the fields of a global setting with the secrets encrypted.
func sealSetting(key string, value map[string]any) (map[string]any, error) {
	sealed := maps.Clone(value)
	for _, field := range secretFields {
		v, ok := value[field]
		if !ok {
			continue
		}
		secret, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s.%s must be a string", key, field)
		}
		stored, err := sealSecret(secret)
		if err != nil {
			return nil, err
		}
		sealed[field] = stored
	}
	return sealed, nil
}

// openSetting decrypts the secrets of a global setting in place. One that cannot be read becomes
// empty, and the error names it.
func openSetting(key string, value map[string]any) error {
	var unreadable []error
	for _, field := range secretFields {
		stored, ok := value[field].(string)
		if !ok {
			continue
		}
		secret, err := openSecret("setting", key+"."+field, stored)
		if err != nil {
			unreadable = append(unreadable, err)
		}
		value[field] = secret
	}
	return errors.Join(unreadable...)
}

// hashToken returns what the database keeps of a token that a link in an email has.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
