package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"uuid"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/secrets"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/storage/redis"
)

// limitApp counts in the test Redis. The tests choose the address of the client, see from.
func limitApp(t *testing.T) accessApp {
	t.Helper()
	testutil.NewTestRedis(t)
	d := testDeps(t)
	d.cfg.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/32")}
	return accessApp{App: newApp(d), pool: d.pool}
}

// signInFrom tries to sign in from the address.
func (a accessApp) signInFrom(t *testing.T, address, email, password string) answer {
	t.Helper()
	return a.send(t, auth{}, http.MethodPost, "/v1/auth/signin",
		fmt.Sprintf(`{"email":%q,"password":%q}`, email, password), "X-Forwarded-For", address)
}

func (a accessApp) failFrom(t *testing.T, address, email string, times int) {
	t.Helper()
	for i := range times {
		assertAnswer(t, fmt.Sprintf("wrong password %d from %s", i+1, address),
			a.signInFrom(t, address, email, "Wrong-Passw0rd"), http.StatusBadRequest, "invalid_credentials")
	}
}

func TestSignIn_LockAndReset(t *testing.T) {
	const newPlace = "203.0.113.99"
	app := limitApp(t)
	email := testutil.User1.Email
	signIn := func(step, address, password string, wantStatus int, wantCode string) {
		t.Helper()
		assertAnswer(t, step, app.signInFrom(t, address, email, password), wantStatus, wantCode)
	}

	// A sign-in forgets the mistakes before it.
	app.failFrom(t, "198.51.100.1", email, 9)
	signIn("after 9 mistakes", "198.51.100.1", "user123", http.StatusOK, "")
	app.failFrom(t, "198.51.100.1", email, 2)
	signIn("after 2 more", "198.51.100.1", "user123", http.StatusOK, "")

	// 11 mistakes so far count for the account. Now one client is locked, and only it.
	app.failFrom(t, "203.0.113.1", strings.ToUpper(email), 10)
	signIn("locked client", "203.0.113.1", "user123", http.StatusTooManyRequests, "rate_limited")
	signIn("another client", newPlace, "user123", http.StatusOK, "")
	app.exec(t, `UPDATE "user" SET current_sign_in_ip = '198.51.100.1', last_sign_in_ip = NULL WHERE id = $1`, testutil.User1.ID)

	// 50 mistakes from many addresses lock the account, but not where its user works.
	app.failFrom(t, "203.0.113.2", email, 10)
	app.failFrom(t, "203.0.113.3", email, 10)
	app.failFrom(t, "203.0.113.4", email, 9)
	signIn("locked account", newPlace, "user123", http.StatusTooManyRequests, "rate_limited")
	signIn("locked account, wrong password", "203.0.113.5", "Wrong-Passw0rd", http.StatusTooManyRequests, "rate_limited")
	signIn("the address of the last sign-in", "198.51.100.1", "user123", http.StatusOK, "")
	assertAnswer(t, "another account", app.signInFrom(t, newPlace, testutil.User2.Email, "user234"), http.StatusOK, "")

	// The link from the email opens the account again, for a locked client too.
	reset := app.send(t, auth{}, http.MethodPost, "/v1/auth/password/reset",
		fmt.Sprintf(`{"token":%q,"new_password":%q}`, resetLink(t, testutil.User1.ID), newPassword), "X-Forwarded-For", "203.0.113.1")
	assertAnswer(t, "password reset", reset, http.StatusOK, "")
	// Whoever knew the old password may be the reason for the reset, and may have signed in with it.
	if known, err := queries.DB.HasSignedInFrom(t.Context(), email, "198.51.100.1/32"); err != nil || known {
		t.Errorf("the address of a sign-in before the reset is known: %v, %v", known, err)
	}
	signIn("after the reset", "203.0.113.1", newPassword, http.StatusOK, "")
}

// Guesses that are sent at the same moment count too.
func TestSignIn_ParallelGuesses(t *testing.T) {
	app := limitApp(t)
	var checked atomic.Int32
	atOnce(20, func(int) int {
		got := app.signInFrom(t, "203.0.113.1", testutil.User1.Email, "Wrong-Passw0rd")
		if got.status == http.StatusBadRequest {
			checked.Add(1)
		}
		return got.status
	})
	if checked.Load() != 10 {
		t.Errorf("%d passwords were checked, want 10", checked.Load())
	}
}

// A failure of the database is not the fault of the user.
func TestSignIn_DatabaseFailureNotCounted(t *testing.T) {
	app := limitApp(t)
	try := func() answer {
		t.Helper()
		return app.signInFrom(t, "203.0.113.1", testutil.User1.Email, "user123")
	}
	app.exec(t, `ALTER TABLE "user" RENAME TO unreachable`)
	for range 11 {
		assertAnswer(t, "broken database", try(), http.StatusInternalServerError, "internal")
	}
	app.exec(t, `ALTER TABLE unreachable RENAME TO "user"`)
	assertAnswer(t, "database works again", try(), http.StatusOK, "")
}

// The answer must not tell that nobody has the address.
func TestSignIn_LockUnknownAddress(t *testing.T) {
	app := limitApp(t)
	app.failFrom(t, "203.0.113.1", "nobody@example.com", 10)
	assertAnswer(t, "locked client", app.signInFrom(t, "203.0.113.1", "nobody@example.com", "Wrong-Passw0rd"), http.StatusTooManyRequests, "rate_limited")
}

// Wrong codes count against the address as wrong passwords do: new challenges give no more guesses.
func TestSignIn_LockTwoFactor(t *testing.T) {
	app := limitApp(t)
	secret, err := secrets.Encrypt([]byte(standTOTP))
	if err != nil {
		t.Fatal(err)
	}
	app.exec(t, `UPDATE "user" SET otp_enabled = true, otp_secret = $2 WHERE id = $1`, testutil.User1.ID, secret)
	try := func(address string) answer {
		t.Helper()
		return app.signInFrom(t, address, testutil.User1.Email, "user123")
	}
	challenge := func(address string) string {
		t.Helper()
		var data struct {
			Challenge string `json:"challenge"`
		}
		got := try(address)
		if err := json.Unmarshal(got.Data, &data); err != nil || data.Challenge == "" {
			t.Fatalf("no challenge in %d %s", got.status, got.body)
		}
		return data.Challenge
	}
	answerFrom := func(address, challenge, code string) answer {
		t.Helper()
		return app.send(t, auth{}, http.MethodPost, "/v1/auth/2fa/challenge",
			fmt.Sprintf(`{"challenge":%q,"code":%q}`, challenge, code), "X-Forwarded-For", address)
	}

	for range 12 { // the right password is not a failure
		assertAnswer(t, "right password", try("203.0.113.1"), http.StatusOK, "")
	}
	for range 2 {
		pending := challenge("203.0.113.2")
		for range 4 {
			assertAnswer(t, "wrong code", answerFrom("203.0.113.2", pending, "abcdefghij"), http.StatusBadRequest, "invalid_2fa_code")
		}
		assertAnswer(t, "last wrong code", answerFrom("203.0.113.2", pending, "abcdefghij"), http.StatusBadRequest, "sign_in_expired")
	}
	assertAnswer(t, "locked client", try("203.0.113.2"), http.StatusTooManyRequests, "rate_limited")
	assertAnswer(t, "another client", answerFrom("203.0.113.1", challenge("203.0.113.1"), totpCode(t, standTOTP)), http.StatusOK, "")
}

// Whoever reads Redis must not learn who signs in here, and no counter may stay for ever.
func TestRateLimit_Keys(t *testing.T) {
	app := limitApp(t)
	app.useMail(t)
	app.failFrom(t, "203.0.113.1", testutil.User1.Email, 1)
	assertAnswer(t, "forgotten password", app.send(t, auth{}, http.MethodPost, "/v1/auth/password/forgot", `{"email":"`+testutil.User1.Email+`"}`), http.StatusOK, "")

	keys, err := redis.Conn.Client().Keys(t.Context(), "rate:*").Result()
	if err != nil || len(keys) != 5 {
		t.Fatalf("keys = %v, %v, want 5", keys, err)
	}
	for _, key := range keys {
		if strings.Contains(key, "@") || strings.Contains(key, "user1") {
			t.Errorf("%s has the email address", key)
		}
		_, name, _ := strings.Cut(key, ":") // the connection adds the prefix of the test again
		if ttl, err := redis.Conn.Client().PTTL(t.Context(), name).Result(); err != nil || ttl <= 0 {
			t.Errorf("%s: lifetime = %v, %v", key, ttl, err)
		}
	}
}

// A client that writes X-Forwarded-For itself does not get a new counter with every address.
func TestRateLimit_SpoofedHeader(t *testing.T) {
	testutil.NewTestRedis(t)
	app := newAccessApp(t) // trusts no proxy

	for i := range 11 {
		req := httptest.NewRequest(http.MethodPost, "/v1/verify/pdf", nil)
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("6.6.6.%d", i))
		req.Header.Set("Origin", "https://app.example.com")
		resp, err := app.Test(req, testutil.WaitForHandler)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		want := http.StatusBadRequest // there is no file
		if i == 10 {
			want = http.StatusTooManyRequests
			// The web app on another domain cannot read the header without this.
			if got := resp.Header.Get("Access-Control-Expose-Headers"); got != "Retry-After, Idempotency-Replayed" {
				t.Errorf("Access-Control-Expose-Headers = %q, want Retry-After, Idempotency-Replayed", got)
			}
		}
		if resp.StatusCode != want {
			t.Errorf("request %d: %d, want %d", i+1, resp.StatusCode, want)
		}
	}
}

// Every request but the last one passes.
func TestRateLimit_Mails(t *testing.T) {
	user := as(t, testutil.User1, "")
	tests := []struct {
		name       string
		max        int
		path       string
		body       string // %d is the number of the request
		wantStatus int
	}{
		{"password reset of one account", 5, "/v1/auth/password/forgot", `{"email":"user1@firmisto.local"}`, http.StatusOK},
		{"password reset of many accounts from one client", 30, "/v1/auth/password/forgot", `{"email":"somebody%d@example.com"}`, http.StatusOK},
		{"change of the email of one user", 5, emailPath, `{"password":"user123","new_email":"new%d@example.com"}`, http.StatusOK},
		{"guesses of the own password", 10, emailPath, `{"password":"Wrong-Passw0rd%d","new_email":"new@example.com"}`, http.StatusBadRequest},
		{"guesses of the own password at another page", 10, "/v1/users/me/password", `{"current_password":"Wrong-Passw0rd%d","new_password":"BrandNewP@ss1"}`, http.StatusBadRequest},
		{"invitations of an organization", 50, "/v1/members/invitations", `{"email":"new%d@example.com","role":"member"}`, http.StatusCreated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := limitApp(t)
			app.useMail(t)
			for i := range tt.max + 1 {
				got := app.send(t, user, http.MethodPost, tt.path, strings.ReplaceAll(tt.body, "%d", fmt.Sprint(i)))
				want := tt.wantStatus
				if i == tt.max {
					want = http.StatusTooManyRequests
				}
				if got.status != want {
					t.Errorf("request %d: %d %s, want %d", i+1, got.status, got.body, want)
				}
			}
		})
	}
}

// The pages of the settings read far more than they write.
func TestRateLimit_Settings(t *testing.T) {
	app := limitApp(t)
	user := as(t, testutil.User1, "")
	read := func(step string) {
		t.Helper()
		assertAnswer(t, step, app.send(t, user, http.MethodGet, "/v1/settings/webhooks", ""), http.StatusOK, "")
	}
	remove := func() answer {
		return app.send(t, user, http.MethodDelete, "/v1/settings/webhooks/"+uuid.NewV4().String(), "")
	}

	for i := range 30 {
		read(fmt.Sprintf("read %d", i+1))
	}
	for i := range 10 {
		assertAnswer(t, fmt.Sprintf("change %d", i+1), remove(), http.StatusNotFound, "not_found")
	}
	assertAnswer(t, "change 11", remove(), http.StatusTooManyRequests, "rate_limited")
	read("read after the changes")
	assertAnswer(t, "another user", app.send(t, as(t, testutil.AdminUser, ""), http.MethodDelete, "/v1/settings/webhooks/"+uuid.NewV4().String(), ""), http.StatusNotFound, "not_found")
}
