package queries

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// openSession signs the user in as they are now and returns the session and its refresh token.
func openSession(t *testing.T, pool *pgxpool.Pool, userID string) (id, token string) {
	t.Helper()

	user, err := NewUserQueries(pool).GetUserByID(t.Context(), userID)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	id = uuid.NewString()
	token = "refresh-" + id
	q := SessionQueries{pool}
	if _, err := q.CreateSession(t.Context(), NewSession{ID: id, User: user, Method: "password", RefreshToken: token, TTL: time.Hour}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	return id, token
}

// What the user had when they proved who they are must still be so.
func TestCreateSession_StaleProof(t *testing.T) {
	users, pool := emptyUserQueries(t)
	q := SessionQueries{pool}

	for name, change := range map[string]string{
		"another password": `UPDATE "user" SET password = 'other' WHERE id = $1`,
		"2FA turned on":    `UPDATE "user" SET otp_enabled = true WHERE id = $1`,
		"archived":         `UPDATE "user" SET archived_at = now() WHERE id = $1`,
	} {
		user := createTestUser(t, users, uuid.NewString()+"@example.com")
		if _, err := pool.Exec(t.Context(), change, user.ID); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		_, err := q.CreateSession(t.Context(), NewSession{ID: uuid.NewString(), User: user, Method: "password", RefreshToken: "t", IP: "203.0.113.9", TTL: time.Hour})
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("%s: err = %v, want pgx.ErrNoRows", name, err)
		}
		var known bool // else the limit of failed sign-ins would let this network in
		if err := pool.QueryRow(t.Context(), `SELECT current_sign_in_ip IS NOT NULL FROM "user" WHERE id = $1`, user.ID).Scan(&known); err != nil || known {
			t.Errorf("%s: the network of the refused sign-in is known: %t, %v", name, known, err)
		}
	}
}

// The database keeps the hash of the refresh token only.
func TestSessions_KeepNoToken(t *testing.T) {
	users, pool := emptyUserQueries(t)
	user := createTestUser(t, users, "first@example.com")
	id, token := openSession(t, pool, user.ID)

	var stored string
	if err := pool.QueryRow(t.Context(), `SELECT refresh_hash FROM session WHERE id = $1`, id).Scan(&stored); err != nil || stored != hashToken(token) {
		t.Errorf("stored %q, %v, want the hash of the token", stored, err)
	}
}

func TestRotateSession(t *testing.T) {
	users, pool := emptyUserQueries(t)
	user := createTestUser(t, users, "first@example.com")
	q := SessionQueries{pool}
	id, first := openSession(t, pool, user.ID)
	rotate := func(old, next string) (RenewedSession, error) {
		return q.RotateSession(t.Context(), Renewal{SessionID: id, Old: old, New: next, Idle: time.Hour, Longest: 2 * time.Hour})
	}
	used := func(token string) (UsedSession, error) {
		return q.SessionOfUsedToken(t.Context(), id, token, 30*time.Second)
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), sql, id); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}

	if got, err := rotate(first, "second"); err != nil || got.UserID != user.ID {
		t.Fatalf("rotate: %+v, %v", got, err)
	}
	if _, err := rotate(first, "fork"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("rotate with the used token: %v, want pgx.ErrNoRows", err)
	}
	if got, err := used(first); err != nil || !got.JustReplaced || got.UserID != user.ID {
		t.Errorf("the token just replaced: %+v, %v", got, err)
	}
	if got, err := used("never issued"); err != nil || got.JustReplaced {
		t.Errorf("another token: %+v, %v, want not just replaced", got, err)
	}
	exec(`UPDATE session SET last_seen_at = now() - interval '31 seconds' WHERE id = $1`)
	if got, err := used(first); err != nil || got.JustReplaced {
		t.Errorf("the token replaced long ago: %+v, %v, want not just replaced", got, err)
	}

	// A renewal never takes the session past the longest time since the sign-in.
	exec(`UPDATE session SET created_at = now() - interval '110 minutes' WHERE id = $1`)
	got, err := rotate("second", "third")
	if left := time.Until(got.ExpiresAt); err != nil || left > 11*time.Minute || left < 9*time.Minute {
		t.Errorf("renewed session ends in %s, %v, want in 10 minutes", left, err)
	}

	exec(`UPDATE session SET expires_at = now() WHERE id = $1`)
	if _, err := rotate("third", "fourth"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("rotate an expired session: %v, want pgx.ErrNoRows", err)
	}
	if _, err := used("second"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("an expired session: %v, want pgx.ErrNoRows", err)
	}
}

func TestRevokeSessions(t *testing.T) {
	users, pool := emptyUserQueries(t)
	user, other := createTestUser(t, users, "first@example.com"), createTestUser(t, users, "second@example.com")
	q := SessionQueries{pool}
	keep, _ := openSession(t, pool, user.ID)
	closed, _ := openSession(t, pool, user.ID)
	foreign, _ := openSession(t, pool, other.ID)
	live := func(userID string) []string {
		t.Helper()
		sessions, err := q.ListSessions(t.Context(), userID)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		ids := []string{}
		for _, s := range sessions {
			ids = append(ids, s.ID)
		}
		return ids
	}

	for _, id := range []string{foreign, uuid.NewString()} {
		if err := q.RevokeSession(t.Context(), user.ID, id); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("revoke a session of another user: %v, want pgx.ErrNoRows", err)
		}
	}
	if err := RevokeSessions(t.Context(), pool, user.ID, keep); err != nil {
		t.Fatalf("revoke others: %v", err)
	}
	if got := live(user.ID); len(got) != 1 || got[0] != keep {
		t.Errorf("sessions = %v, want %s only, not %s", got, keep, closed)
	}
	if got := live(other.ID); len(got) != 1 {
		t.Errorf("sessions of another user = %v, want one", got)
	}
	if err := RevokeSessions(t.Context(), pool, user.ID, ""); err != nil || len(live(user.ID)) != 0 {
		t.Errorf("revoke all: %v, left %v", err, live(user.ID))
	}

	if _, err := pool.Exec(t.Context(), `UPDATE session SET expires_at = now() WHERE id = $1`, foreign); err != nil {
		t.Fatalf("expire: %v", err)
	}
	stays, _ := openSession(t, pool, other.ID)
	if err := q.DeleteEndedSessions(t.Context()); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got := text(t, pool, `SELECT string_agg(id::text, ',') FROM session`); got != stays {
		t.Errorf("rows left: %s, want %s only", got, stays)
	}
}
