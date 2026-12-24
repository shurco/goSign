package queries

import (
	"errors"
	"fmt"
	"sync"
	"testing"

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

func TestCreateUser_ConcurrentFirst(t *testing.T) {
	q, pool := emptyUserQueries(t)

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
