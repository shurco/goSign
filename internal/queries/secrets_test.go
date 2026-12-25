package queries

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/secrets"
	"github.com/shurco/gosign/internal/testutil"
)

// section of the README tells what to do about a secret that cannot be read.
const section = `"Secrets that cannot be read" in README.md`

func text(t *testing.T, pool *pgxpool.Pool, query string, args ...any) string {
	t.Helper()

	var value string
	if err := pool.QueryRow(t.Context(), query, args...).Scan(&value); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return value
}

func setKey(t *testing.T, fill byte) {
	t.Helper()

	if err := secrets.SetKey([secrets.KeySize]byte(bytes.Repeat([]byte{fill}, secrets.KeySize))); err != nil {
		t.Fatalf("set key: %v", err)
	}
}

// Processes that start together agree on one check record, and all of them start.
func TestSecrets_TwoServersFirstStart(t *testing.T) {
	pool := testutil.NewTestDB(t)

	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			<-start
			if err := CheckSecretKey(t.Context(), pool); err != nil {
				t.Errorf("first start: %v", err)
			}
		})
	}
	close(start)
	wg.Wait()

	const stored = `SELECT string_agg(value::text, '') FROM setting WHERE key = 'secret_key_check'`
	before := text(t, pool, stored)
	if err := CheckSecretKey(t.Context(), pool); err != nil {
		t.Errorf("restart: %v", err)
	}
	t.Cleanup(func() { testutil.UseSecretKey(t) })
	setKey(t, 1)
	if err := CheckSecretKey(t.Context(), pool); err == nil || !strings.Contains(err.Error(), "GOSIGN_SECRET_KEY") || !strings.Contains(err.Error(), section) {
		t.Errorf("start with another key: %v, want an error that names GOSIGN_SECRET_KEY and the way out", err)
	}
	if text(t, pool, stored) != before {
		t.Error("a later start changed the check record")
	}
}

// A secret of an old database stops only what needs it: the error names the record and not the
// value, and the value stays as it is.
func TestSecrets_PlaintextRejected(t *testing.T) {
	const plain = "old-plain-text"
	assertError := func(t *testing.T, err error, table, record string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), table) || !strings.Contains(err.Error(), record) || !strings.Contains(err.Error(), section) || strings.Contains(err.Error(), plain) {
			t.Errorf("err = %v, want one that names %s, %s and the way out, without the value", err, table, record)
		}
	}
	pool := testutil.NewTestDB(t)

	for key, field := range map[string]string{
		"smtp": "smtp_pass", "sms": "twilio_auth_token", "storage": "secret_access_key", "geolocation": "maxmind_license_key",
	} {
		t.Run(key, func(t *testing.T) {
			q := NewSettingQueries(pool)
			stored := func() string { return text(t, pool, `SELECT value->>$2 FROM setting WHERE key = $1`, key, field) }
			if _, err := pool.Exec(t.Context(), `UPDATE setting SET value = value || jsonb_build_object($2::text, $3::text) WHERE key = $1`, key, field, plain); err != nil {
				t.Fatalf("store plain text: %v", err)
			}

			_, err := q.GetGlobalSetting(t.Context(), key)
			assertError(t, err, "setting", key+"."+field)

			// The page of the settings opens, and shows the secret as one that is not set.
			all, err := q.GetAllGlobalSettings(t.Context())
			if err != nil || all[key][field] != "" {
				t.Errorf("all settings: %s = %v, %v, want an empty secret", field, all[key][field], err)
			}
			value, err := q.PatchGlobalSetting(t.Context(), key, map[string]any{"other": "new"}, "test")
			if err != nil || value[field] != "" || value["other"] != "new" {
				t.Errorf("another field: %v, %v, want it saved and an empty secret", value, err)
			}
			if got := stored(); got != plain {
				t.Errorf("stored = %q, want it unchanged", got)
			}

			// The next write replaces it.
			if _, err := q.PatchGlobalSetting(t.Context(), key, map[string]any{field: "new-secret"}, "test"); err != nil {
				t.Fatalf("enter the secret again: %v", err)
			}
			if value, err := q.GetGlobalSetting(t.Context(), key); err != nil || value[field] != "new-secret" {
				t.Errorf("setting = %v, %v, want the new secret", value, err)
			}
		})
	}

	t.Run("webhook", func(t *testing.T) {
		q, org := NewWebhookQueries(pool), testutil.User1.OrganizationID
		old, good := &models.Webhook{URL: "old", Events: []string{"*"}, Secret: "s", Enabled: true}, &models.Webhook{URL: "good", Events: []string{"*"}, Secret: "good-secret", Enabled: true}
		for _, hook := range []*models.Webhook{old, good} {
			if err := q.CreateWebhook(t.Context(), org, hook); err != nil {
				t.Fatalf("create webhook: %v", err)
			}
		}
		if _, err := pool.Exec(t.Context(), `UPDATE webhook SET secret = $2 WHERE id = $1`, old.ID, plain); err != nil {
			t.Fatalf("store plain text: %v", err)
		}

		_, err := q.WebhookForDelivery(t.Context(), org, old.ID)
		assertError(t, err, "webhook", old.ID)
		if hook, err := q.WebhookForDelivery(t.Context(), org, good.ID); err != nil || hook.Secret != "good-secret" {
			t.Errorf("the other webhook = %+v, %v, want it with its secret", hook, err)
		}
		if list, err := q.ListWebhooks(t.Context(), org); err != nil || len(list) != 2 {
			t.Errorf("list = %+v, %v, want both", list, err)
		}
		if err := q.UpdateWebhook(t.Context(), org, &models.Webhook{ID: old.ID, URL: "new", Events: []string{"*"}, Enabled: true}); err != nil {
			t.Errorf("update without a secret: %v", err)
		}
		if got := text(t, pool, `SELECT secret FROM webhook WHERE id = $1`, old.ID); got != plain {
			t.Errorf("stored = %q, want it unchanged", got)
		}
	})

	t.Run("user", func(t *testing.T) {
		q := NewUserQueries(pool)
		if _, err := pool.Exec(t.Context(), `UPDATE "user" SET otp_secret = jsonb_build_object('secret', $2::text), otp_enabled = true WHERE id = $1`, testutil.User1.ID, plain); err != nil {
			t.Fatalf("store plain text: %v", err)
		}

		_, err := q.GetOTPSecret(t.Context(), testutil.User1.ID)
		assertError(t, err, "user", testutil.User1.ID)
		if _, err := q.GetUserByID(t.Context(), testutil.User1.ID); err != nil { // to reset the password, for example
			t.Errorf("get user: %v", err)
		}
		if got := text(t, pool, `SELECT otp_secret->>'secret' FROM "user" WHERE id = $1`, testutil.User1.ID); got != plain {
			t.Errorf("stored = %q, want it unchanged", got)
		}
	})
}

// An empty secret is not a secret: it means that there is none.
func TestSecrets_EmptyStaysEmpty(t *testing.T) {
	pool := testutil.NewTestDB(t)
	settings, hooks := NewSettingQueries(pool), NewWebhookQueries(pool)

	if _, err := settings.PatchGlobalSetting(t.Context(), "smtp", map[string]any{"smtp_pass": ""}, "email"); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if value, err := settings.GetGlobalSetting(t.Context(), "smtp"); err != nil || value["smtp_pass"] != "" {
		t.Errorf("setting = %v, %v, want an empty password", value, err)
	}
	hook := &models.Webhook{URL: "a", Events: []string{"*"}, Enabled: true}
	if err := hooks.CreateWebhook(t.Context(), testutil.User1.OrganizationID, hook); err != nil {
		t.Fatalf("create webhook: %v", err)
	}
	if got := text(t, pool, `SELECT secret || (SELECT value->>'smtp_pass' FROM setting WHERE key = 'smtp') FROM webhook WHERE id = $1`, hook.ID); got != "" {
		t.Errorf("stored = %q, want nothing", got)
	}
	if secret, err := NewUserQueries(pool).GetOTPSecret(t.Context(), testutil.User1.ID); err != nil || secret != "" {
		t.Errorf("2FA secret of a user without 2FA = %q, %v, want none", secret, err)
	}
}

// A secret that is not a string cannot be encrypted, and is not stored as it is.
func TestPatchGlobalSetting_SecretNotString(t *testing.T) {
	q := NewSettingQueries(testutil.NewTestDB(t))

	if _, err := q.PatchGlobalSetting(t.Context(), "smtp", map[string]any{"smtp_pass": 12345678}, "email"); err == nil || strings.Contains(err.Error(), "12345678") {
		t.Errorf("err = %v, want one without the value", err)
	}
	if value, err := q.GetGlobalSetting(t.Context(), "smtp"); err != nil || value["smtp_pass"] != "" {
		t.Errorf("setting = %v, %v, want the seeded one", value, err)
	}
}

// Who reads the database or its copy cannot use the links in the emails.
func TestTokensHashed(t *testing.T) {
	pool := testutil.NewTestDB(t)
	q := NewUserQueries(pool)

	for table, f := range map[string]struct {
		create   func() (string, error)
		validate func(token string) (string, error)
		use      func(token string) error
	}{
		"password_reset_token": {
			func() (string, error) { return q.CreatePasswordResetToken(t.Context(), testutil.User1.ID, time.Hour) },
			func(token string) (string, error) { return q.ValidatePasswordResetToken(t.Context(), token) },
			func(token string) error { return q.MarkPasswordResetTokenAsUsed(t.Context(), token) },
		},
		"email_verification_token": {
			func() (string, error) {
				return q.CreateEmailVerificationToken(t.Context(), testutil.User1.ID, time.Hour)
			},
			func(token string) (string, error) { return q.ValidateEmailVerificationToken(t.Context(), token) },
			func(token string) error { return q.MarkEmailVerificationTokenAsUsed(t.Context(), token) },
		},
	} {
		token, err := f.create()
		if err != nil {
			t.Fatalf("%s: create: %v", table, err)
		}
		sum := sha256.Sum256([]byte(token))
		stored := text(t, pool, `SELECT token FROM `+table)
		if stored != hex.EncodeToString(sum[:]) {
			t.Errorf("%s: the stored value is not the SHA-256 of the token", table)
		}

		if userID, err := f.validate(token); err != nil || userID != testutil.User1.ID {
			t.Errorf("%s: validate = %q, %v, want the user", table, userID, err)
		}
		if _, err := f.validate(stored); err == nil {
			t.Errorf("%s: the stored value works as a token", table)
		}
		if err := f.use(token); err != nil {
			t.Errorf("%s: use: %v", table, err)
		}
		if _, err := f.validate(token); err == nil {
			t.Errorf("%s: a used token works", table)
		}
	}

	token, err := q.CreatePasswordResetToken(t.Context(), testutil.User1.ID, time.Hour)
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	stored := text(t, pool, `SELECT token FROM password_reset_token WHERE used_at IS NULL`)
	if _, err := q.ResetPassword(t.Context(), stored, "stolen"); err == nil {
		t.Error("the stored value resets the password")
	}
	if userID, err := q.ResetPassword(t.Context(), token, "new"); err != nil || userID != testutil.User1.ID {
		t.Errorf("reset = %q, %v, want the user", userID, err)
	}
}
