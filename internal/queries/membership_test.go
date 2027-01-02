package queries

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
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
	for _, c := range []struct {
		name, orgID, userID string
		want                Membership
	}{
		{"owner", acme, testutil.User1.ID, Membership{Role: models.OrganizationRoleOwner}},
		{"member", acme, testutil.User2.ID, Membership{Role: models.OrganizationRoleMember}},
		{"server admin is a member like the others", acme, testutil.AdminUser.ID, Membership{Role: models.OrganizationRoleMember, ServerAdmin: true}},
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

	// A request also needs its session: the test database has one for every user, with the id of the user.
	request := func(name, sessionID string, works bool) {
		t.Helper()
		_, err := q.ResolveRequest(t.Context(), acme, testutil.User1.ID, sessionID)
		if works != (err == nil) || (!works && !errors.Is(err, pgx.ErrNoRows)) {
			t.Errorf("%s: %v, want a membership: %t", name, err, works)
		}
	}
	request("own session", testutil.User1.ID, true)
	request("session of another user", testutil.User2.ID, false)
	request("unknown session", uuid.NewString(), false)
	exec(`UPDATE session SET expires_at = now() WHERE id = $1`, testutil.User1.ID)
	request("expired session", testutil.User1.ID, false)
	exec(`UPDATE session SET expires_at = now() + interval '1 hour', revoked_at = now() WHERE id = $1`, testutil.User1.ID)
	request("revoked session", testutil.User1.ID, false)

	exec(`UPDATE "user" SET archived_at = now() WHERE id = $1`, testutil.User2.ID)
	assertNone("archived user", acme, testutil.User2.ID)
	exec(`UPDATE organization SET archived_at = now() WHERE id = $1`, acme)
	assertNone("archived organization", acme, testutil.User1.ID)
}
