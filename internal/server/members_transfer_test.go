package server

import (
	"net/http"
	"testing"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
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
