package queries

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// A session that a change of the password has ended cannot change anything, even with a request that
// was let in before.
func TestChangesOfEndedSession(t *testing.T) {
	q, pool := emptyUserQueries(t)
	user := createTestUser(t, q, "first@example.com")
	mine, _ := openSession(t, pool, user.ID)
	other, _ := openSession(t, pool, user.ID)

	if err := q.UpdatePassword(t.Context(), user.ID, mine, "second"); err != nil {
		t.Fatalf("update password: %v", err)
	}

	nothing := func(Querier) error { return nil }
	for name, change := range map[string]func() error{
		"password":       func() error { return q.UpdatePassword(t.Context(), user.ID, other, "third") },
		"2FA enable":     func() error { return q.Enable2FA(t.Context(), user.ID, other, "secret", 1, nil, nothing) },
		"2FA disable":    func() error { return q.Disable2FA(t.Context(), user.ID, other, nothing) },
		"recovery codes": func() error { return q.ReplaceRecoveryCodes(t.Context(), user.ID, other, nil, nothing) },
		"email": func() error {
			return q.RequestEmailChange(t.Context(), user.ID, other, "new@example.com", func(Querier, string) error { return nil })
		},
	} {
		if err := change(); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("%s: err = %v, want pgx.ErrNoRows", name, err)
		}
	}

	got, err := q.GetUserByID(t.Context(), user.ID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if got.Password != "second" || got.OTPEnabled {
		t.Errorf("password = %q, 2FA = %t, want second, false", got.Password, got.OTPEnabled)
	}
	if err := q.Enable2FA(t.Context(), user.ID, mine, "secret", 1, nil, nothing); err != nil {
		t.Errorf("the session of the change: %v", err)
	}
}

// Both change the user and use up the reset links, so they must lock the rows in the same order.
func TestUpdateAndResetPassword_Parallel(t *testing.T) {
	q, pool := emptyUserQueries(t)
	user := createTestUser(t, q, "first@example.com")

	for range 30 {
		current, _ := openSession(t, pool, user.ID)
		link, err := q.CreatePasswordResetToken(t.Context(), user.ID, time.Hour)
		if err != nil {
			t.Fatalf("create reset token: %v", err)
		}

		var updateErr, resetErr error
		var wg sync.WaitGroup
		wg.Go(func() { updateErr = q.UpdatePassword(t.Context(), user.ID, current, "own") })
		wg.Go(func() { _, resetErr = q.ResetPassword(t.Context(), link, "reset") })
		wg.Wait()

		for name, err := range map[string]error{"update": updateErr, "reset": resetErr} {
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("%s: %v", name, err)
			}
		}
		if (updateErr == nil) == (resetErr == nil) {
			t.Fatalf("update: %v, reset: %v, want exactly one to win", updateErr, resetErr)
		}
	}
}
