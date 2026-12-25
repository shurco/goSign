package queries

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
)

func TestMembershipResolve(t *testing.T) {
	pool := testutil.NewTestDB(t)
	q := MembershipQueries{pool}
	acme := newOrganization(t, pool, testutil.User1.ID, testutil.AdminUser.ID, testutil.User2.ID)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}
	exec(`UPDATE "user" SET session_version = 7 WHERE id = $1`, testutil.User2.ID)

	for _, c := range []struct {
		name, orgID, userID string
		want                Membership
	}{
		{"owner", acme, testutil.User1.ID, Membership{Role: models.OrganizationRoleOwner, SessionVersion: 1}},
		{"member", acme, testutil.User2.ID, Membership{Role: models.OrganizationRoleMember, SessionVersion: 7}},
		{"server admin is a member like the others", acme, testutil.AdminUser.ID, Membership{Role: models.OrganizationRoleMember, ServerAdmin: true, SessionVersion: 1}},
	} {
		if got, err := q.Resolve(t.Context(), c.orgID, c.userID); err != nil || got != c.want {
			t.Errorf("%s: %+v, %v, want %+v", c.name, got, err, c.want)
		}
	}

	assertNone := func(name, orgID, userID string) {
		t.Helper()
		if got, err := q.Resolve(t.Context(), orgID, userID); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("%s: %+v, %v, want pgx.ErrNoRows", name, got, err)
		}
	}
	assertNone("server admin in a foreign organization", testutil.User1.OrganizationID, testutil.AdminUser.ID)
	assertNone("unknown organization", uuid.NewString(), testutil.User1.ID)

	exec(`UPDATE "user" SET archived_at = now() WHERE id = $1`, testutil.User2.ID)
	assertNone("archived user", acme, testutil.User2.ID)
	exec(`UPDATE organization SET archived_at = now() WHERE id = $1`, acme)
	assertNone("archived organization", acme, testutil.User1.ID)
}
