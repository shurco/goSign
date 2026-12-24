package queries

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
)

func emptyUserQueries(t *testing.T) (*UserQueries, *pgxpool.Pool) {
	t.Helper()

	pool := testutil.NewTestDB(t)
	if _, err := pool.Exec(t.Context(), `TRUNCATE "user" CASCADE`); err != nil {
		t.Fatalf("truncate users: %v", err)
	}
	return NewUserQueries(pool), pool
}

func createTestUser(t *testing.T, q *UserQueries, email string) *UserRecord {
	t.Helper()

	user, err := q.CreateUser(t.Context(), email, "hash", "Test", "User")
	if err != nil {
		t.Fatalf("create user %s: %v", email, err)
	}
	return user
}

// assertAccess checks the role and the verification state of a user record.
func assertAccess(t *testing.T, user *UserRecord, role models.UserRole, verified bool) {
	t.Helper()

	if user.Role != int(role) || user.EmailVerified != verified || (user.EmailVerifiedAt != nil) != verified {
		t.Errorf("%s: role=%d verified=%t verifiedAt=%v, want role=%d verified=%t",
			user.Email, user.Role, user.EmailVerified, user.EmailVerifiedAt, role, verified)
	}
}

func assertStoredAccess(t *testing.T, q *UserQueries, email string, role models.UserRole, verified bool) {
	t.Helper()

	user, err := q.GetUserByEmail(t.Context(), email)
	if err != nil {
		t.Fatalf("get user %s: %v", email, err)
	}
	assertAccess(t, user, role, verified)
}

func assertHasUsers(t *testing.T, q *UserQueries, want bool) {
	t.Helper()

	got, err := q.HasUsers(t.Context())
	if err != nil {
		t.Fatalf("has users: %v", err)
	}
	if got != want {
		t.Errorf("HasUsers = %t, want %t", got, want)
	}
}

func TestCreateUser_FirstIsAdmin(t *testing.T) {
	q, _ := emptyUserQueries(t)
	assertHasUsers(t, q, false)

	first := createTestUser(t, q, "first@example.com")
	second := createTestUser(t, q, "second@example.com")
	assertHasUsers(t, q, true)

	assertAccess(t, first, models.UserRoleAdmin, true)
	assertStoredAccess(t, q, first.Email, models.UserRoleAdmin, true)
	assertAccess(t, second, models.UserRoleUser, false)
	assertStoredAccess(t, q, second.Email, models.UserRoleUser, false)
}

func TestCreateUser_PersonalOrganization(t *testing.T) {
	q, pool := emptyUserQueries(t)

	for _, tt := range []struct{ email, firstName, lastName, want string }{
		{"ann@example.com", "Ann", "Lee", "Ann Lee"},
		{"nameless@example.com", "", "", "nameless@example.com"},
		{"long@example.com", strings.Repeat("ю", 200), strings.Repeat("я", 200), strings.Repeat("ю", 200) + " " + strings.Repeat("я", 54)},
	} {
		user, err := q.CreateUser(t.Context(), tt.email, "hash", tt.firstName, tt.lastName)
		if err != nil {
			t.Fatalf("create user %s: %v", tt.email, err)
		}

		var name, role string
		err = pool.QueryRow(t.Context(), `
			SELECT o.name, m.role FROM organization o JOIN organization_member m ON m.organization_id = o.id AND m.user_id = $2
			WHERE o.id = $1 AND o.personal_user_id = $2
		`, user.AccountID, user.ID).Scan(&name, &role)
		if err != nil {
			t.Fatalf("personal organization of %s: %v", tt.email, err)
		}
		if name != tt.want || role != "owner" {
			t.Errorf("%s: name = %q, role = %q, want %q, owner", tt.email, name, role, tt.want)
		}
	}
}

func TestCreateUser_ConcurrentFirst(t *testing.T) {
	q, pool := emptyUserQueries(t)

	// The lock works only at READ COMMITTED: a stricter level takes the snapshot
	// before the wait. CreateUser must not depend on the database default.
	if _, err := pool.Exec(t.Context(), `
		DO $$ BEGIN
			EXECUTE format('ALTER DATABASE %I SET default_transaction_isolation = "repeatable read"', current_database());
		END $$`); err != nil {
		t.Fatalf("set default isolation: %v", err)
	}
	pool.Reset() // reconnect with the new default

	// The pool connects lazily: without open connections the calls run one by
	// one and the test passes even with no lock in CreateUser.
	var conns []*pgxpool.Conn
	for range min(8, pool.Config().MaxConns) {
		conn, err := pool.Acquire(t.Context())
		if err != nil {
			t.Fatalf("acquire connection: %v", err)
		}
		conns = append(conns, conn)
	}
	for _, conn := range conns {
		conn.Release()
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			<-start
			if _, err := q.CreateUser(t.Context(), fmt.Sprintf("user%d@example.com", i), "hash", "Test", "User"); err != nil {
				t.Errorf("create user %d: %v", i, err)
			}
		})
	}
	close(start)
	wg.Wait()

	var users, admins int
	err := pool.QueryRow(t.Context(),
		`SELECT count(*), count(*) FILTER (WHERE role = $1) FROM "user"`, models.UserRoleAdmin,
	).Scan(&users, &admins)
	if err != nil {
		t.Fatalf("count users: %v", err)
	}
	if users != 8 || admins != 1 {
		t.Errorf("users=%d admins=%d, want users=8 admins=1", users, admins)
	}
}

// expires_at has no time zone, so a local time would shift the expiry by the UTC offset.
func TestTokensValidOutsideUTC(t *testing.T) {
	q, _ := emptyUserQueries(t)
	user := createTestUser(t, q, "first@example.com")

	prev := time.Local
	t.Cleanup(func() { time.Local = prev })

	for _, offset := range []int{-5, 5} {
		time.Local = time.FixedZone("test", offset*3600)

		live, err := q.CreatePasswordResetToken(t.Context(), user.ID, time.Hour)
		if err != nil {
			t.Fatalf("create reset token: %v", err)
		}
		if _, err := q.ValidatePasswordResetToken(t.Context(), live); err != nil {
			t.Errorf("UTC%+d: live reset token rejected: %v", offset, err)
		}

		expired, err := q.CreateEmailVerificationToken(t.Context(), user.ID, -time.Hour)
		if err != nil {
			t.Fatalf("create verification token: %v", err)
		}
		if _, err := q.ValidateEmailVerificationToken(t.Context(), expired); err == nil {
			t.Errorf("UTC%+d: expired verification token accepted", offset)
		}
	}
}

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

func TestHasRecentEmailVerificationToken(t *testing.T) {
	q, _ := emptyUserQueries(t)
	user := createTestUser(t, q, "first@example.com")
	other := createTestUser(t, q, "second@example.com")

	assertRecent := func(step, userID string, within time.Duration, want bool) {
		t.Helper()
		got, err := q.HasRecentEmailVerificationToken(t.Context(), userID, within)
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if got != want {
			t.Errorf("%s: recent = %t, want %t", step, got, want)
		}
	}

	assertRecent("no token", user.ID, time.Minute, false)
	token, err := q.CreateEmailVerificationToken(t.Context(), user.ID, time.Hour)
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	assertRecent("new token", user.ID, time.Minute, true)
	assertRecent("older than the window", user.ID, 0, false)
	assertRecent("another user", other.ID, time.Minute, false)

	if err := q.MarkEmailVerificationTokenAsUsed(t.Context(), token); err != nil {
		t.Fatalf("mark token as used: %v", err)
	}
	assertRecent("used token", user.ID, time.Minute, false)
}

func TestPromoteToAdmin(t *testing.T) {
	q, pool := emptyUserQueries(t)
	createTestUser(t, q, "first@example.com")
	user := createTestUser(t, q, "second@example.com")

	if err := q.PromoteToAdmin(t.Context(), user.Email); err != nil {
		t.Fatalf("promote: %v", err)
	}
	assertStoredAccess(t, q, user.Email, models.UserRoleAdmin, true)

	archived := createTestUser(t, q, "archived@example.com")
	if _, err := pool.Exec(t.Context(), `UPDATE "user" SET archived_at = NOW() WHERE id = $1`, archived.ID); err != nil {
		t.Fatalf("archive user: %v", err)
	}

	// Sign-in and sign-up compare addresses exactly and skip archived users.
	for _, email := range []string{"nobody@example.com", "Second@example.com", archived.Email} {
		if err := q.PromoteToAdmin(t.Context(), email); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("promote %s: err = %v, want pgx.ErrNoRows", email, err)
		}
	}
}
