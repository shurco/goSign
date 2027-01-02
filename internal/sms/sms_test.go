package sms

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func save(t *testing.T, change map[string]any) {
	t.Helper()

	settings := map[string]any{
		"twilio_enabled": true, "twilio_account_sid": "AC/1", "twilio_auth_token": "hidden", "twilio_from_number": "+15550000",
	}
	maps.Copy(settings, change)
	if _, err := queries.DB.PatchGlobalSetting(t.Context(), "sms", settings, "sms"); err != nil {
		t.Fatalf("save settings: %v", err)
	}
}

func useDB(t *testing.T) {
	t.Helper()

	previous := queries.DB
	queries.New(testutil.NewTestDB(t))
	t.Cleanup(func() { queries.DB = previous })
}

func TestReady(t *testing.T) {
	useDB(t)
	if ready, err := Ready(t.Context()); ready || err != nil {
		t.Errorf("without settings: Ready() = %t, %v, want false", ready, err)
	}
	for _, tt := range []struct {
		key   string
		value any
		want  bool
	}{
		{"twilio_enabled", true, true},
		{"twilio_enabled", "true", true},
		{"twilio_enabled", false, false},
		{"twilio_enabled", "false", false},
		{"twilio_account_sid", "", false},
		{"twilio_auth_token", "", false},
		{"twilio_from_number", "", false},
	} {
		save(t, map[string]any{tt.key: tt.value})
		if got, err := Ready(t.Context()); got != tt.want || err != nil {
			t.Errorf("%s = %#v: Ready() = %t, %v, want %t", tt.key, tt.value, got, err, tt.want)
		}
		if tt.want {
			continue
		}
		if err := Send(t.Context(), "", ""); !errors.Is(err, ErrNotConfigured) {
			t.Errorf("%s = %#v: Send() = %v, want ErrNotConfigured", tt.key, tt.value, err)
		}
	}
}

// Nobody knows whether the token works, but a token that is not used does not matter.
func TestReady_SettingsBroken(t *testing.T) {
	useDB(t)
	exec := func(query string) {
		t.Helper()
		if _, err := queries.DB.Pool.Exec(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	save(t, nil)
	exec(`UPDATE setting SET value = value || '{"twilio_auth_token":"not-encrypted"}' WHERE key = 'sms'`)
	if ready, err := Ready(t.Context()); ready || !errors.Is(err, queries.ErrSecretUnreadable) {
		t.Errorf("unreadable token: Ready() = %t, %v, want ErrSecretUnreadable", ready, err)
	}
	exec(`UPDATE setting SET value = value || '{"twilio_enabled":false}' WHERE key = 'sms'`)
	if ready, err := Ready(t.Context()); ready || err != nil {
		t.Errorf("turned off: Ready() = %t, %v, want false", ready, err)
	}
	exec(`DROP TABLE setting`)
	if ready, err := Ready(t.Context()); ready || err == nil {
		t.Errorf("no table: Ready() = %t, %v, want an error", ready, err)
	}
}

func TestSend(t *testing.T) {
	useDB(t)
	save(t, nil)

	var (
		status int
		answer string
		cut    error
	)
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	http.DefaultTransport = roundTripper(func(r *http.Request) (*http.Response, error) {
		if cut != nil {
			return nil, cut
		}
		user, password, _ := r.BasicAuth()
		if got := r.URL.String(); got != "https://api.twilio.com/2010-04-01/Accounts/AC%2F1/Messages.json" || user != "AC/1" || password != "hidden" {
			t.Errorf("request to %s by %s:%s", got, user, password)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(answer)), Request: r}, nil
	})

	for _, tt := range []struct {
		status    int
		answer    string
		text      string // of the error
		shown     string
		permanent bool
	}{
		{201, `{"sid":"SM1"}`, "", "", false},
		{400, `{"code":21211,"message":"secret"}`, "sms: twilio answered 400 with the code 21211", "secret", true},
		{400, `{"code":21614,"message":"secret"}`, "sms: twilio answered 400 with the code 21614", "secret", true},
		{400, `{"code":21610,"message":"secret"}`, "sms: twilio answered 400 with the code 21610", "secret", true},
		{400, `{"code":21212,"message":"secret"}`, "sms: twilio answered 400 with the code 21212", "secret", false}, // the sender
		{401, `{"code":20003,"message":"secret"}`, "sms: twilio answered 401 with the code 20003", "secret", false},
		{429, `{"code":20429,"message":"secret"}`, "sms: twilio answered 429 with the code 20429", "secret", false},
		{502, `<html>secret`, "sms: twilio answered 502 with the code 0", "Bad Gateway", false},
	} {
		t.Run(fmt.Sprint(tt.status, tt.answer), func(t *testing.T) {
			status, answer = tt.status, tt.answer
			err := Send(t.Context(), "+15550101", "Hi")
			if tt.text == "" {
				if err != nil {
					t.Errorf("Send() = %v", err)
				}
				return
			}
			got, ok := errors.AsType[*Error](err)
			if !ok || got.Error() != tt.text || got.Answer != tt.shown || got.Permanent != tt.permanent {
				t.Errorf("Send() = %+v, want %q, %q, permanent %t", err, tt.text, tt.shown, tt.permanent)
			}
		})
	}

	cut = errors.New("no route")
	if err := Send(t.Context(), "+15550101", "Hi"); err == nil || err.Error() != "sms: no route" {
		t.Errorf("Send() = %v, want the error without the address", err)
	}
}
