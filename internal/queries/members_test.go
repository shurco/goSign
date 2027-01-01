package queries

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

// Who has been removed while their own request was on its way has no role any more, so with
// three owners two of them cannot remove each other either.
func TestChangeMember_ActorAtThatMoment(t *testing.T) {
	pool := testutil.NewTestDB(t)
	q := NewOrganizationQueries(pool)
	acme := newOrganization(t, pool, testutil.User1.ID, testutil.User2.ID)
	var member string
	if err := pool.QueryRow(t.Context(), `SELECT id FROM organization_member WHERE organization_id = $1 AND user_id = $2`, acme, testutil.User2.ID).Scan(&member); err != nil {
		t.Fatalf("get member: %v", err)
	}

	for actor, want := range map[string]models.OrganizationRole{
		testutil.User1.ID: models.OrganizationRoleOwner, testutil.User2.ID: models.OrganizationRoleMember, testutil.AdminUser.ID: "",
	} {
		err := q.RemoveOrganizationMember(t.Context(), acme, MemberChange{
			ActorID: actor, MemberID: member,
			Allowed: func(role models.OrganizationRole, m models.OrganizationMember) bool {
				if role != want || m.UserID != testutil.User2.ID || m.Role != models.OrganizationRoleMember {
					t.Errorf("actor role = %q, member = %+v, want %q and the member", role, m, want)
				}
				return false
			},
		})
		if !errors.Is(err, ErrMemberForbidden) {
			t.Errorf("refused change: %v, want ErrMemberForbidden", err)
		}
	}

	change := MemberChange{ActorID: testutil.User1.ID, MemberID: member, Allowed: func(models.OrganizationRole, models.OrganizationMember) bool { return true }}
	if err := q.RemoveOrganizationMember(t.Context(), testutil.User1.OrganizationID, change); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("member of another organization: %v, want pgx.ErrNoRows", err)
	}
	if err := q.ArchiveOrganization(t.Context(), acme); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if err := q.RemoveOrganizationMember(t.Context(), acme, change); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("member of an archived organization: %v, want pgx.ErrNoRows", err)
	}
	if err := q.ArchiveOrganization(t.Context(), acme); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("archive twice: %v, want pgx.ErrNoRows", err)
	}
}
