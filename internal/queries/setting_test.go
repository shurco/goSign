package queries

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/shurco/firmisto/internal/testutil"
)

// Changes of different fields at the same time do not undo each other.
func TestPatchGlobalSetting_Concurrent(t *testing.T) {
	q := NewSettingQueries(testutil.NewTestDB(t))
	const changes = 20

	var wg sync.WaitGroup
	for i := range changes {
		wg.Go(func() {
			if _, err := q.PatchGlobalSetting(t.Context(), "new", map[string]any{fmt.Sprint(i): i}, "test"); err != nil {
				t.Errorf("patch %d: %v", i, err)
			}
		})
	}
	wg.Wait()

	if value, err := q.GetGlobalSetting(t.Context(), "new"); err != nil || len(value) != changes {
		t.Errorf("setting = %v, %v, want %d fields", value, err, changes)
	}
}

// The check sees the saved value, nobody can change it meanwhile, and its error writes nothing.
func TestPatchGlobalSettingIf(t *testing.T) {
	pool := testutil.NewTestDB(t)
	q := NewSettingQueries(pool)
	patch := map[string]any{"smtp_host": "new"}
	refused := errors.New("refused")

	_, err := q.PatchGlobalSettingIf(t.Context(), "missing", patch, "test", func(saved map[string]any, hasSecret bool) error {
		if len(saved) != 0 || hasSecret {
			t.Errorf("no setting: saved = %v, secret %t", saved, hasSecret)
		}
		return refused
	})
	if !errors.Is(err, refused) {
		t.Errorf("refused patch: %v, want the error of the check", err)
	}
	if n := text(t, pool, `SELECT count(*)::text FROM setting WHERE key = 'missing'`); n != "0" {
		t.Error("a refused patch created the setting")
	}

	for name, secret := range map[string]string{"readable": "", "not readable": "enc:v1:unreadable"} {
		if _, err := q.PatchGlobalSetting(t.Context(), "smtp", map[string]any{"smtp_host": "old", "smtp_pass": "p"}, "email"); err != nil {
			t.Fatalf("save: %v", err)
		}
		if secret != "" {
			if _, err := pool.Exec(t.Context(), `UPDATE setting SET value = value || jsonb_build_object('smtp_pass', $1::text) WHERE key = 'smtp'`, secret); err != nil {
				t.Fatalf("damage the secret: %v", err)
			}
		}
		value, err := q.PatchGlobalSettingIf(t.Context(), "smtp", patch, "email", func(saved map[string]any, hasSecret bool) error {
			if saved["smtp_host"] != "old" || !hasSecret || saved["smtp_pass"] == secret {
				t.Errorf("%s: saved host %v, secret %t", name, saved["smtp_host"], hasSecret)
			}
			_, err := pool.Exec(t.Context(), `SELECT 1 FROM setting WHERE key = 'smtp' FOR UPDATE NOWAIT`)
			if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.Code != "55P03" {
				t.Errorf("%s: another change: %v, want a locked row", name, err)
			}
			return nil
		})
		if err != nil || value["smtp_host"] != "new" {
			t.Errorf("%s: patch = %v, %v", name, value["smtp_host"], err)
		}
	}
}
