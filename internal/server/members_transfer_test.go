package server

import (
	"net/http"
	"testing"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

const (
	transferPath = membersPath + "/transfer"
	leavePath    = membersPath + "/leave"
)

// roleOf is the role of the user in the organization.
func (a accessApp) roleOf(t *testing.T, orgID, userID string) models.OrganizationRole {
	t.Helper()

	var role models.OrganizationRole
	if err := a.pool.QueryRow(t.Context(), `SELECT role FROM organization_member WHERE organization_id = $1 AND user_id = $2`, orgID, userID).Scan(&role); err != nil {
		t.Fatalf("read role: %v", err)
	}
	return role
}

func transferTo(memberID string) string { return `{"member_id":"` + memberID + `"}` }

// The last owner stays until the ownership is somebody else's.
func TestMembers_LastOwner(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	owner := as(t, testutil.User1, org)

	app.assert(t, owner, http.MethodPost, leavePath, "", http.StatusConflict, "last_owner")
	app.assert(t, owner, http.MethodPost, transferPath, transferTo(app.memberID(t, org, testutil.User2.ID)), http.StatusOK, "")

	if got, want := app.roleOf(t, org, testutil.User1.ID), models.OrganizationRoleAdmin; got != want {
		t.Errorf("former owner = %s, want %s", got, want)
	}
	if got, want := app.roleOf(t, org, testutil.User2.ID), models.OrganizationRoleOwner; got != want {
		t.Errorf("new owner = %s, want %s", got, want)
	}
	app.assert(t, owner, http.MethodPost, leavePath, "", http.StatusOK, "")
	app.assert(t, as(t, testutil.User2, org), http.MethodPost, leavePath, "", http.StatusConflict, "last_owner")
}

func TestMembers_AdminCannotTouchOwner(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleAdmin)
	admin := as(t, testutil.User2, org)
	owner := app.memberID(t, org, testutil.User1.ID)
	before := app.organizationData(t)

	app.assert(t, admin, http.MethodPut, membersPath+"/"+owner, `{"role":"member"}`, http.StatusForbidden, "forbidden")
	app.assert(t, admin, http.MethodDelete, membersPath+"/"+owner, "", http.StatusForbidden, "forbidden")
	app.assert(t, admin, http.MethodPost, transferPath, transferTo(app.memberID(t, org, testutil.User2.ID)), http.StatusForbidden, "forbidden")
	if app.organizationData(t) != before {
		t.Error("an administrator has changed the owner")
	}
}

func TestTransfer_Refused(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	owner := as(t, testutil.User1, org)

	app.assert(t, owner, http.MethodPost, transferPath, transferTo(app.memberID(t, org, testutil.User1.ID)), http.StatusForbidden, "forbidden")

	// The personal organization stays with its person.
	home := testutil.User1.OrganizationID
	other := app.addMember(t, home, testutil.User2.ID, models.OrganizationRoleMember)
	app.assert(t, as(t, testutil.User1, home), http.MethodPost, transferPath, transferTo(other), http.StatusConflict, "personal_organization")

	// A member of another organization is not found.
	app.assert(t, owner, http.MethodPost, transferPath, transferTo(other), http.StatusNotFound, "not_found")
}

// Of two transfers of one owner at the same moment one succeeds.
func TestTransfer_ConcurrentKeepsOneOwner(t *testing.T) {
	app := newAccessApp(t)

	for range 10 {
		org := app.organization(t, models.OrganizationRoleMember)
		owner := as(t, testutil.User1, org)
		ids := []string{
			app.memberID(t, org, testutil.User2.ID),
			app.addMember(t, org, testutil.AdminUser.ID, models.OrganizationRoleMember),
		}

		var answers [2]answer
		won := atOnce(2, func(i int) int {
			answers[i] = app.send(t, owner, http.MethodPost, transferPath, transferTo(ids[i]))
			return answers[i].status
		})

		var owners int
		if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM organization_member WHERE organization_id = $1 AND role = 'owner'`, org).Scan(&owners); err != nil {
			t.Fatalf("count owners: %v", err)
		}
		if won != 1 || owners != 1 {
			t.Fatalf("succeeded = %d, owners = %d, want 1, 1: %v", won, owners, answers)
		}
	}
}

// DELETE removes somebody else, also for an owner who is not the last one.
func TestMembers_NobodyRemovesThemself(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleOwner)
	before := app.organizationData(t)

	app.assert(t, as(t, testutil.User1, org), http.MethodDelete, membersPath+"/"+app.memberID(t, org, testutil.User1.ID), "", http.StatusForbidden, "forbidden")
	if app.organizationData(t) != before {
		t.Error("the owner has removed themself")
	}
}

func TestTransfer_ArchivedUser(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	member := app.memberID(t, org, testutil.User2.ID)
	app.exec(t, `UPDATE "user" SET archived_at = now() WHERE id = $1`, testutil.User2.ID)

	app.assert(t, as(t, testutil.User1, org), http.MethodPost, transferPath, transferTo(member), http.StatusNotFound, "not_found")
}

// Whether the member goes or the ownership comes first, one of the two is refused and the
// organization keeps its one owner.
func TestTransfer_TargetGoesAtTheSameTime(t *testing.T) {
	app := newAccessApp(t)

	for name, removed := range map[string]bool{"leaves": false, "is removed": true} {
		t.Run(name, func(t *testing.T) {
			for range 10 {
				org := app.organization(t, models.OrganizationRoleMember)
				owner, target := as(t, testutil.User1, org), as(t, testutil.User2, org)
				member := app.memberID(t, org, testutil.User2.ID)

				var answers [2]answer
				won := atOnce(2, func(i int) int {
					switch {
					case i == 0:
						answers[i] = app.send(t, owner, http.MethodPost, transferPath, transferTo(member))
					case removed:
						answers[i] = app.send(t, owner, http.MethodDelete, membersPath+"/"+member, "")
					default:
						answers[i] = app.send(t, target, http.MethodPost, leavePath, "")
					}
					return answers[i].status
				})

				var owners int
				if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM organization_member WHERE organization_id = $1 AND role = 'owner'`, org).Scan(&owners); err != nil {
					t.Fatalf("count owners: %v", err)
				}
				if won != 1 || owners != 1 {
					t.Fatalf("succeeded = %d, owners = %d, want 1, 1: %v", won, owners, answers)
				}
			}
		})
	}
}

// An administrator neither revokes nor replaces the invitation of an administrator.
func TestInvite_AdministratorsBelongToOwners(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleAdmin)
	owner, admin := as(t, testutil.User1, org), as(t, testutil.User2, org)
	app.useMail(t)
	app.assert(t, owner, http.MethodPost, invitePath, inviteBody("boss@example.com", "admin"), http.StatusCreated, "")
	var id string
	if err := app.pool.QueryRow(t.Context(), `SELECT id FROM organization_invitation WHERE organization_id = $1`, org).Scan(&id); err != nil {
		t.Fatalf("read invitation: %v", err)
	}
	before := app.organizationData(t)

	app.assert(t, admin, http.MethodDelete, invitePath+"/"+id, "", http.StatusForbidden, "forbidden")
	app.assert(t, admin, http.MethodPost, invitePath, inviteBody("Boss@Example.com", "member"), http.StatusForbidden, "forbidden")
	if app.organizationData(t) != before {
		t.Error("an administrator has changed the invitation of an owner")
	}
	app.assert(t, owner, http.MethodDelete, invitePath+"/"+id, "", http.StatusOK, "")
}
