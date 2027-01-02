package sealing

import (
	"errors"
	"testing"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/sign"
)

func TestLoadTSA(t *testing.T) {
	pool := testutil.NewTestDB(t)
	settings := queries.NewSettingQueries(pool)
	save := func(value map[string]any) {
		t.Helper()
		if _, err := settings.PatchGlobalSetting(t.Context(), TSASetting, value, TSASetting); err != nil {
			t.Fatal(err)
		}
	}
	want := func(step string, want *sign.TSA) {
		t.Helper()
		got, err := LoadTSA(t.Context(), settings)
		if err != nil || (got == nil) != (want == nil) || got != nil && *got != *want {
			t.Errorf("%s: %+v, %v, want %+v", step, got, err, want)
		}
	}

	want("nothing is saved", nil)
	save(map[string]any{"url": "http://tsa.example", "username": "acme", "tsa_password": "secret"})
	want("saved", &sign.TSA{URL: "http://tsa.example", User: "acme", Password: "secret"})
	save(map[string]any{"url": "", "username": "", "tsa_password": ""})
	want("removed", nil)

	// Without the password there is no sealing, and no lower level.
	save(map[string]any{"url": "http://tsa.example", "username": "acme"})
	if _, err := pool.Exec(t.Context(), `UPDATE setting SET value = value || '{"tsa_password":"plain text"}' WHERE key = $1`, TSASetting); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadTSA(t.Context(), settings); got != nil || !errors.Is(err, queries.ErrSecretUnreadable) {
		t.Errorf("unreadable password: %+v, %v, want ErrSecretUnreadable", got, err)
	}
}
