package queries

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/testutil"
)

// Of requests at once with one recovery code only one gets through.
func TestRecovery_OneTimeConcurrent(t *testing.T) {
	testutil.UseSecretKey(t)
	users, pool := emptyUserQueries(t)
	user := createTestUser(t, users, "first@example.com")
	id, _ := openSession(t, pool, user.ID)
	nothing := func(Querier) error { return nil }
	if err := users.Enable2FA(t.Context(), user.ID, id, "JBSWY3DPEHPK3PXP", 1, []string{"abcde-fghij"}, nothing); err != nil {
		t.Fatalf("enable: %v", err)
	}

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		used int
	)
	for range 8 {
		wg.Go(func() {
			ok, err := users.UseRecoveryCode(t.Context(), user.ID, "ABCDE FGHIJ", nothing)
			if err != nil {
				t.Errorf("use: %v", err)
			}
			if ok {
				mu.Lock()
				used++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if used != 1 {
		t.Errorf("the code was used %d times, want once", used)
	}
}

func TestUseOTPStep(t *testing.T) {
	testutil.UseSecretKey(t)
	users, pool := emptyUserQueries(t)
	user := createTestUser(t, users, "first@example.com")
	if ok, err := users.UseOTPStep(t.Context(), user.ID, 10); err != nil || ok {
		t.Errorf("without 2FA: %t, %v, want false", ok, err)
	}
	id, _ := openSession(t, pool, user.ID)
	if err := users.Enable2FA(t.Context(), user.ID, id, "JBSWY3DPEHPK3PXP", 10, nil, func(Querier) error { return nil }); err != nil {
		t.Fatalf("enable: %v", err)
	}

	for _, tt := range []struct {
		step int64
		ok   bool
	}{{10, false}, {9, false}, {11, true}, {11, false}} {
		if ok, err := users.UseOTPStep(t.Context(), user.ID, tt.step); err != nil || ok != tt.ok {
			t.Errorf("step %d: %t, %v, want %t", tt.step, ok, err, tt.ok)
		}
	}
}

// A recovery code works for its user only, and of requests at once with one code of the app only
// one gets through.
func TestTwoFactorCodes_OwnerAndOnce(t *testing.T) {
	testutil.UseSecretKey(t)
	users, pool := emptyUserQueries(t)
	nothing := func(Querier) error { return nil }
	enable := func(email, code string) string {
		t.Helper()
		user := createTestUser(t, users, email)
		id, _ := openSession(t, pool, user.ID)
		if err := users.Enable2FA(t.Context(), user.ID, id, "JBSWY3DPEHPK3PXP", 1, []string{code}, nothing); err != nil {
			t.Fatalf("enable: %v", err)
		}
		return user.ID
	}
	first, second := enable("first@example.com", "abcde-fghij"), enable("second@example.com", "klmno-pqrst")

	if ok, err := users.UseRecoveryCode(t.Context(), second, "abcde-fghij", nothing); err != nil || ok {
		t.Errorf("the code of another user: %t, %v, want false", ok, err)
	}
	if ok, err := users.UseRecoveryCode(t.Context(), first, "abcde-fghij", nothing); err != nil || !ok {
		t.Errorf("the own code afterwards: %t, %v, want true", ok, err)
	}

	var (
		wg   sync.WaitGroup
		used atomic.Int32
	)
	for range 8 {
		wg.Go(func() {
			ok, err := users.UseOTPStep(t.Context(), first, 2)
			if err != nil {
				t.Errorf("use: %v", err)
			}
			if ok {
				used.Add(1)
			}
		})
	}
	wg.Wait()
	if used.Load() != 1 {
		t.Errorf("the step was used %d times, want once", used.Load())
	}
}

// A reset takes 2FA, the recovery codes and the sessions, of the user with the address only.
func TestResetTwoFactor(t *testing.T) {
	testutil.UseSecretKey(t)
	users, pool := emptyUserQueries(t)
	user := createTestUser(t, users, "first@example.com")
	id, _ := openSession(t, pool, user.ID)
	if err := users.Enable2FA(t.Context(), user.ID, id, "JBSWY3DPEHPK3PXP", 1, []string{"abcde-fghij"}, func(Querier) error { return nil }); err != nil {
		t.Fatalf("enable: %v", err)
	}
	var told string
	reset := func(email string) error {
		return users.ResetTwoFactor(t.Context(), email, func(_ Querier, userID string) error {
			told = userID
			return nil
		})
	}

	if err := reset("nobody@example.com"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("unknown address: %v, want pgx.ErrNoRows", err)
	}
	if err := reset("First@Example.com"); err != nil || told != user.ID {
		t.Fatalf("reset: %v, told %q", err, told)
	}
	var left string
	if err := pool.QueryRow(t.Context(), `
		SELECT concat_ws(' ', otp_enabled, otp_secret = '', otp_last_step IS NULL,
			(SELECT count(*) FROM recovery_code), (SELECT count(*) FROM session WHERE revoked_at IS NULL))
		FROM "user" WHERE id = $1`, user.ID).Scan(&left); err != nil || left != "f t t 0 0" {
		t.Errorf("after the reset: %q, %v, want f t t 0 0", left, err)
	}
	if err := reset("first@example.com"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("without 2FA: %v, want pgx.ErrNoRows", err)
	}
}
