package queries

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// The password was compared before somebody else has changed it, so the answer is too old to act on.
func TestChangesOfStaleSession(t *testing.T) {
	q, _ := emptyUserQueries(t)
	user := createTestUser(t, q, "first@example.com")

	version, err := q.UpdatePassword(t.Context(), user.ID, "second", user.SessionVersion)
	if err != nil || version != user.SessionVersion+1 {
		t.Fatalf("update password: version = %d, %v, want %d", version, err, user.SessionVersion+1)
	}

	for name, change := range map[string]func() (int, error){
		"password":    func() (int, error) { return q.UpdatePassword(t.Context(), user.ID, "third", user.SessionVersion) },
		"2FA enable":  func() (int, error) { return q.Enable2FA(t.Context(), user.ID, "secret", user.SessionVersion) },
		"2FA disable": func() (int, error) { return q.Disable2FA(t.Context(), user.ID, user.SessionVersion) },
	} {
		if _, err := change(); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("%s: err = %v, want pgx.ErrNoRows", name, err)
		}
	}

	got, err := q.GetUserByID(t.Context(), user.ID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if got.Password != "second" || got.OTPEnabled || got.SessionVersion != version {
		t.Errorf("password = %q, 2FA = %t, version = %d, want second, false, %d", got.Password, got.OTPEnabled, got.SessionVersion, version)
	}
}

// Both change the user and use up the reset links, so they must lock the rows in the same order.
func TestUpdateAndResetPassword_Parallel(t *testing.T) {
	q, _ := emptyUserQueries(t)
	user := createTestUser(t, q, "first@example.com")

	for range 30 {
		current, err := q.GetUserByID(t.Context(), user.ID)
		if err != nil {
			t.Fatalf("get user: %v", err)
		}
		link, err := q.CreatePasswordResetToken(t.Context(), user.ID, time.Hour)
		if err != nil {
			t.Fatalf("create reset token: %v", err)
		}

		var updateErr, resetErr error
		var wg sync.WaitGroup
		wg.Go(func() { _, updateErr = q.UpdatePassword(t.Context(), user.ID, "own", current.SessionVersion) })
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
