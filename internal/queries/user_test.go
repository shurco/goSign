package queries

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

func emptyUserQueries(t *testing.T) (*UserQueries, *pgxpool.Pool) {
	t.Helper()

	pool := testutil.NewTestDB(t)
	if _, err := pool.Exec(t.Context(), `TRUNCATE "user" CASCADE`); err != nil {
		t.Fatalf("truncate users: %v", err)
	}
	return NewUserQueries(pool), pool
}

// addUser creates the next user of the server; the first one is its administrator.
func addUser(t *testing.T, q *UserQueries, email, firstName, lastName string) (*UserRecord, error) {
	t.Helper()

	hasUsers, err := q.HasUsers(t.Context())
	if err != nil {
		t.Fatalf("has users: %v", err)
	}
	if !hasUsers {
		return q.CreateFirstAdmin(t.Context(), email, "hash", firstName, lastName)
	}
	return q.CreateInvitedUser(t.Context(), email, "hash", firstName, lastName, "", nil)
}

func createTestUser(t *testing.T, q *UserQueries, email string) *UserRecord {
	t.Helper()

	user, err := addUser(t, q, email, "Test", "User")
	if err != nil {
		t.Fatalf("create user %s: %v", email, err)
	}
	return user
}

// assertAccess checks the role and the verification state of a user record.
func assertAccess(t *testing.T, user *UserRecord, role models.UserRole, verified bool) {
	t.Helper()

	if user.Role != int(role) || user.EmailVerified != verified {
		t.Errorf("%s: role=%d verified=%t, want role=%d verified=%t",
			user.Email, user.Role, user.EmailVerified, role, verified)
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

// Without the setup link nobody is the first user, and with it nobody is the second.
func TestCreateUser_FirstOnlyBySetup(t *testing.T) {
	q, _ := emptyUserQueries(t)

	if _, err := q.CreateInvitedUser(t.Context(), "first@example.com", "hash", "Test", "User", "", nil); !errors.Is(err, ErrNoUsers) {
		t.Errorf("sign-up on a new server: %v, want ErrNoUsers", err)
	}
	assertHasUsers(t, q, false)
	createTestUser(t, q, "first@example.com")
	if _, err := q.CreateFirstAdmin(t.Context(), "second@example.com", "hash", "Test", "User"); !errors.Is(err, ErrHasUsers) {
		t.Errorf("a second administrator: %v, want ErrHasUsers", err)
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
		user, err := addUser(t, q, tt.email, tt.firstName, tt.lastName)
		if err != nil {
			t.Fatalf("create user %s: %v", tt.email, err)
		}

		var name, role string
		err = pool.QueryRow(t.Context(), `
			SELECT o.name, m.role FROM organization o JOIN organization_member m ON m.organization_id = o.id AND m.user_id = $1
			WHERE o.personal_user_id = $1
		`, user.ID).Scan(&name, &role)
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
	// before the wait. CreateFirstAdmin must not depend on the database default.
	if _, err := pool.Exec(t.Context(), `
		DO $$ BEGIN
			EXECUTE format('ALTER DATABASE %I SET default_transaction_isolation = "repeatable read"', current_database());
		END $$`); err != nil {
		t.Fatalf("set default isolation: %v", err)
	}
	pool.Reset() // reconnect with the new default

	// The pool connects lazily: without open connections the calls run one by
	// one and the test passes even with no lock in CreateFirstAdmin.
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
			_, err := q.CreateFirstAdmin(t.Context(), fmt.Sprintf("user%d@example.com", i), "hash", "Test", "User")
			if err != nil && !errors.Is(err, ErrHasUsers) {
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
	if users != 1 || admins != 1 {
		t.Errorf("users=%d admins=%d, want users=1 admins=1", users, admins)
	}
}

// A local time must not shift the expiry by the UTC offset.
func TestTokensValidOutsideUTC(t *testing.T) {
	const marker = "FIRMISTO_TEST_ZONE"
	if os.Getenv(marker) == "" {
		// Goroutines of the pool read time.Local, so a test cannot change it: each zone gets a process.
		for _, zone := range []string{"Etc/GMT+5", "Etc/GMT-5"} {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestTokensValidOutsideUTC$")
			cmd.Env = append(os.Environ(), "TZ="+zone, marker+"=1")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s: %v\n%s", zone, err, out)
			}
		}
		return
	}
	if _, offset := time.Now().Zone(); offset == 0 {
		t.Fatalf("TZ=%s did not move the local time from UTC", os.Getenv("TZ"))
	}

	q, _ := emptyUserQueries(t)
	user := createTestUser(t, q, "first@example.com")

	live, err := q.CreatePasswordResetToken(t.Context(), user.ID, time.Hour)
	if err != nil {
		t.Fatalf("create reset token: %v", err)
	}
	if _, err := q.ValidatePasswordResetToken(t.Context(), live); err != nil {
		t.Errorf("live reset token rejected: %v", err)
	}

	expired, err := q.CreateEmailVerificationToken(t.Context(), user.ID, -time.Hour)
	if err != nil {
		t.Fatalf("create verification token: %v", err)
	}
	if _, err := q.ValidateEmailVerificationToken(t.Context(), expired); err == nil {
		t.Error("expired verification token accepted")
	}
}

func TestPromoteToAdmin(t *testing.T) {
	q, pool := emptyUserQueries(t)
	createTestUser(t, q, "first@example.com")
	user := createTestUser(t, q, "second@example.com")

	if err := q.PromoteToAdmin(t.Context(), "Second@Example.com"); err != nil {
		t.Fatalf("promote: %v", err)
	}
	assertStoredAccess(t, q, user.Email, models.UserRoleAdmin, true)

	archived := createTestUser(t, q, "archived@example.com")
	if _, err := pool.Exec(t.Context(), `UPDATE "user" SET archived_at = NOW() WHERE id = $1`, archived.ID); err != nil {
		t.Fatalf("archive user: %v", err)
	}

	// Sign-in skips archived users too.
	for _, email := range []string{"nobody@example.com", archived.Email} {
		if err := q.PromoteToAdmin(t.Context(), email); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("promote %s: err = %v, want pgx.ErrNoRows", email, err)
		}
	}
}

// The columns of the names allow NULL, and such a person can sign in and change the password too.
func TestGetUser_NoNames(t *testing.T) {
	q, pool := emptyUserQueries(t)
	user := createTestUser(t, q, "nameless@example.com")
	if _, err := pool.Exec(t.Context(), `UPDATE "user" SET first_name = NULL, last_name = NULL WHERE id = $1`, user.ID); err != nil {
		t.Fatal(err)
	}

	if got, err := q.GetUserByID(t.Context(), user.ID); err != nil || got.FirstName != "" || got.LastName != "" {
		t.Errorf("by id: %+v, %v", got, err)
	}
	if got, err := q.GetUserByEmail(t.Context(), user.Email); err != nil || got.FirstName != "" || got.LastName != "" {
		t.Errorf("by email: %+v, %v", got, err)
	}
	if err := q.LinkIdentity(t.Context(), user.ID, "https://id.example.com", "s-1", user.Email, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := q.UserByIdentity(t.Context(), "https://id.example.com", "s-1"); err != nil || got.FirstName != "" || got.LastName != "" {
		t.Errorf("by identity: %+v, %v", got, err)
	}
}
