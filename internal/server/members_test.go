package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
)

const membersPath = "/v1/members"

func (a accessApp) memberID(t *testing.T, orgID, userID string) string {
	t.Helper()

	var id string
	if err := a.pool.QueryRow(t.Context(), `SELECT id FROM organization_member WHERE organization_id = $1 AND user_id = $2`, orgID, userID).Scan(&id); err != nil {
		t.Fatalf("read member: %v", err)
	}
	return id
}

func (a accessApp) addMember(t *testing.T, orgID, userID string, role models.OrganizationRole) string {
	t.Helper()

	a.exec(t, `INSERT INTO organization_member (organization_id, user_id, role) VALUES ($1, $2, $3)`, orgID, userID, role)
	return a.memberID(t, orgID, userID)
}

// Of two owners who act at the same moment one stays.
func TestLastOwner_Concurrent(t *testing.T) {
	app := newAccessApp(t)
	users := []testutil.FixtureUser{testutil.User1, testutil.User2}

	for name, tt := range map[string]struct {
		method, body string
		target       int // whose membership: 0 is the own one, 1 is the one of the other owner
	}{
		"both leave":         {http.MethodDelete, "", 0},
		"remove each other":  {http.MethodDelete, "", 1},
		"both step down":     {http.MethodPut, `{"role":"member"}`, 0},
		"degrade each other": {http.MethodPut, `{"role":"member"}`, 1},
	} {
		t.Run(name, func(t *testing.T) {
			for range 10 {
				org := app.organization(t, models.OrganizationRoleOwner)
				senders := []auth{as(t, users[0], org), as(t, users[1], org)}
				ids := []string{app.memberID(t, org, users[0].ID), app.memberID(t, org, users[1].ID)}

				var answers [2]answer
				won := atOnce(2, func(i int) int {
					answers[i] = app.send(t, senders[i], tt.method, membersPath+"/"+ids[(i+tt.target)%2], tt.body)
					return answers[i].status
				})

				var owners int
				if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM organization_member WHERE organization_id = $1 AND role = 'owner'`, org).Scan(&owners); err != nil {
					t.Fatalf("count owners: %v", err)
				}
				if won != 1 || owners != 1 {
					t.Fatalf("succeeded = %d, owners = %d, want 1, 1: %v", won, owners, answers)
				}
				for _, got := range answers {
					if tt.target == 0 && got.status != http.StatusOK && got.Code != "last_owner" {
						t.Errorf("refused: %d %s, want last_owner", got.status, got.body)
					}
				}
			}
		})
	}
}

func TestLastOwner_Refused(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	owner := as(t, testutil.User1, org)
	path := membersPath + "/" + app.memberID(t, org, testutil.User1.ID)
	before := app.organizationData(t)

	app.assert(t, owner, http.MethodDelete, path, "", http.StatusConflict, "last_owner")
	app.assert(t, owner, http.MethodPut, path, `{"role":"admin"}`, http.StatusConflict, "last_owner")
	if app.organizationData(t) != before {
		t.Error("the last owner was changed")
	}
	app.assert(t, owner, http.MethodPut, path, `{"role":"owner"}`, http.StatusOK, "")

	// An owner whose account is archived cannot look after the organization.
	app.addMember(t, org, testutil.AdminUser.ID, models.OrganizationRoleOwner)
	app.exec(t, `UPDATE "user" SET archived_at = now() WHERE id = $1`, testutil.AdminUser.ID)
	app.assert(t, owner, http.MethodDelete, path, "", http.StatusConflict, "last_owner")

	app.assert(t, owner, http.MethodPut, membersPath+"/"+app.memberID(t, org, testutil.User2.ID), `{"role":"owner"}`, http.StatusOK, "")
	app.assert(t, owner, http.MethodDelete, path, "", http.StatusOK, "")
}

// A person falls back to the personal organization, so nobody takes it from them, a second owner either.
func TestMember_PersonalOrganization(t *testing.T) {
	app := newAccessApp(t)
	org := testutil.User1.AccountID
	path := membersPath + "/" + app.memberID(t, org, testutil.User1.ID)
	refused := func(name string, sender auth) {
		t.Helper()
		for method, body := range map[string]string{http.MethodDelete: "", http.MethodPut: `{"role":"viewer"}`} {
			if got := app.send(t, sender, method, path, body); got.status != http.StatusConflict || got.Code != "personal_organization" {
				t.Errorf("%s: %s: %d %s, want 409 personal_organization", name, method, got.status, got.body)
			}
		}
	}

	refused("the only owner", as(t, testutil.User1, org))
	app.addMember(t, org, testutil.User2.ID, models.OrganizationRoleOwner)
	before := app.organizationData(t)
	refused("the person", as(t, testutil.User1, org))
	refused("second owner", as(t, testutil.User2, org))
	if app.organizationData(t) != before {
		t.Error("the owner of a personal organization was changed")
	}

	// For the second owner it is an ordinary organization, which they may leave.
	second := as(t, testutil.User2, org)
	if got := app.me(t, second, http.MethodGet, "")["organization"].(map[string]any); got["id"] != org || got["personal"] != false {
		t.Errorf("organization of the second owner = %v, want %s, not personal", got, org)
	}
	if list := app.send(t, second, http.MethodGet, organizationsPath, ""); strings.Count(list.body, `"personal":true`) != 1 {
		t.Errorf("organizations of the second owner: %s, want one personal", list.body)
	}
	app.assert(t, second, http.MethodDelete, membersPath+"/"+app.memberID(t, org, testutil.User2.ID), "", http.StatusOK, "")
}

func TestMember_Leave(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)

	for _, role := range []models.OrganizationRole{"owner", "admin", "member", "viewer"} {
		t.Run(string(role), func(t *testing.T) {
			org := app.organization(t, models.OrganizationRoleOwner)
			s := issue(t, org)
			template := app.newSignable(t, s.auth())
			doc := app.newDocument(t, s.auth(), template, 1)
			app.exec(t, `UPDATE organization_member SET role = $3 WHERE organization_id = $1 AND user_id = $2`, org, testutil.User2.ID, role)
			templates, documents := app.templateData(t), app.documentData(t)
			path := membersPath + "/" + app.memberID(t, org, testutil.User2.ID)

			app.assert(t, app.asKey(t, org), http.MethodDelete, path, "", http.StatusForbidden, "forbidden")
			app.assert(t, s.auth(), http.MethodDelete, path, "", http.StatusOK, "")

			app.assert(t, s.auth(), http.MethodGet, "/v1/users/me", "", http.StatusUnauthorized, "session_revoked")
			assertOrganization(t, sessionFrom(t, app.refresh(t, s.Refresh)), testutil.User2.AccountID)
			if app.templateData(t) != templates || app.documentData(t) != documents {
				t.Error("the templates or documents have changed")
			}
			owner := as(t, testutil.User1, org)
			app.assert(t, owner, http.MethodGet, "/v1/templates/"+template, "", http.StatusOK, "")
			app.assert(t, owner, http.MethodGet, "/v1/signing-links/"+doc.ID, "", http.StatusOK, "")
		})
	}
}

func TestMembers_ForeignOrg(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	foreign := app.memberID(t, org, testutil.User2.ID)
	before := app.organizationData(t)

	// User1 owns both organizations, but works in the personal one.
	for name, sender := range map[string]auth{"owner at home": as(t, testutil.User1, ""), "member at home": as(t, testutil.User2, "")} {
		for _, id := range []string{foreign, uuid.NewString(), "abc"} {
			app.assertNotFound(t, name, sender, []settingsRequest{
				{http.MethodPut, membersPath + "/" + id, `{"role":"viewer"}`}, {http.MethodDelete, membersPath + "/" + id, ""},
				{http.MethodDelete, membersPath + "/invitations/" + id, ""},
			})
		}
		if list := app.send(t, sender, http.MethodGet, membersPath, ""); list.status != http.StatusOK || strings.Contains(list.body, foreign) {
			t.Errorf("%s: %d %s, want only the members of the personal organization", name, list.status, list.body)
		}
	}
	if app.organizationData(t) != before {
		t.Error("a refused request changed the data")
	}
}

// Who may change whom. The target is a third person with the given role.
func TestMembers_Rights(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleAdmin)
	owner, second := as(t, testutil.User1, org), as(t, testutil.User2, org)
	target := app.addMember(t, org, testutil.AdminUser.ID, models.OrganizationRoleMember)
	path := membersPath + "/" + target

	for _, tt := range []struct{ sender, from, to string }{ // an empty to removes the member
		{"admin", "admin", "member"}, {"admin", "owner", "member"}, {"admin", "member", "admin"}, {"admin", "member", "owner"},
		{"admin", "admin", ""}, {"admin", "owner", ""},
		{"member", "viewer", "member"}, {"member", "viewer", ""}, {"viewer", "viewer", "member"}, {"viewer", "viewer", ""},
	} {
		app.exec(t, `UPDATE organization_member SET role = $2 WHERE id = $1`, target, tt.from)
		app.exec(t, `UPDATE organization_member SET role = $3 WHERE organization_id = $1 AND user_id = $2`, org, testutil.User2.ID, tt.sender)
		method, body := http.MethodPut, `{"role":"`+tt.to+`"}`
		if tt.to == "" {
			method, body = http.MethodDelete, ""
		}
		if got := app.send(t, second, method, path, body); got.status != http.StatusForbidden || got.Code != "forbidden" {
			t.Errorf("%+v: %d %s, want 403", tt, got.status, got.body)
		}
	}

	// Nobody raises the own role.
	own := membersPath + "/" + app.memberID(t, org, testutil.User2.ID)
	for _, role := range []string{"admin", "member", "viewer"} {
		app.exec(t, `UPDATE organization_member SET role = $2 WHERE organization_id = $1 AND user_id = $3`, org, role, testutil.User2.ID)
		before := app.organizationData(t)
		for _, to := range []string{"owner", "admin"} {
			app.assert(t, second, http.MethodPut, own, `{"role":"`+to+`"}`, http.StatusForbidden, "forbidden")
		}
		if app.organizationData(t) != before {
			t.Errorf("%s has changed the own role", role)
		}
	}

	app.exec(t, `UPDATE organization_member SET role = 'admin' WHERE organization_id = $1 AND user_id = $2`, org, testutil.User2.ID)
	app.exec(t, `UPDATE organization_member SET role = 'member' WHERE id = $1`, target)
	const invitations = membersPath + "/invitations"
	app.useMailbox(t)
	app.assert(t, second, http.MethodPost, invitations, `{"email":"a@example.com","role":"admin"}`, http.StatusForbidden, "forbidden")
	app.assert(t, second, http.MethodPost, invitations, `{"email":"a@example.com","role":"member"}`, http.StatusCreated, "")
	app.assert(t, owner, http.MethodPost, invitations, `{"email":"b@example.com","role":"admin"}`, http.StatusCreated, "")
	app.assert(t, second, http.MethodPut, path, `{"role":"viewer"}`, http.StatusOK, "")
	for _, role := range []string{"admin", "owner", "member"} {
		app.assert(t, owner, http.MethodPut, path, `{"role":"`+role+`"}`, http.StatusOK, "")
	}
	for _, body := range []string{`{}`, `{"role":"boss"}`, `{`} {
		app.assert(t, owner, http.MethodPut, path, body, http.StatusBadRequest, "validation_failed")
	}
	app.assert(t, second, http.MethodDelete, path, "", http.StatusOK, "")
}

func TestMembers_NoInvitationTokens(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	owner, viewer := as(t, testutil.User1, org), as(t, testutil.User2, org)
	const path = membersPath + "/invitations"
	app.useMailbox(t)

	created := app.send(t, owner, http.MethodPost, path, `{"email":"new@example.com","role":"member"}`)
	if created.status != http.StatusCreated {
		t.Fatalf("invite: %d %s", created.status, created.body)
	}
	members, invitations := app.send(t, viewer, http.MethodGet, membersPath, ""), app.send(t, owner, http.MethodGet, path, "")
	if members.status != http.StatusOK || strings.Contains(members.body, "new@example.com") {
		t.Errorf("members: %d %s, want no invitations", members.status, members.body)
	}
	for name, got := range map[string]answer{"invite": created, "members": members, "invitations": invitations} {
		if strings.Contains(got.body, "token") {
			t.Errorf("%s: the answer has a token: %s", name, got.body)
		}
	}

	var list struct {
		Invitations []models.OrganizationInvitation `json:"invitations"`
	}
	if err := json.Unmarshal(invitations.Data, &list); err != nil || len(list.Invitations) != 1 {
		t.Fatalf("invitations: %d %s, want one", invitations.status, invitations.body)
	}
	one := path + "/" + list.Invitations[0].ID
	app.assert(t, viewer, http.MethodGet, path, "", http.StatusForbidden, "forbidden")
	app.assert(t, viewer, http.MethodPost, path, `{"email":"a@example.com","role":"member"}`, http.StatusForbidden, "forbidden")
	app.assert(t, viewer, http.MethodDelete, one, "", http.StatusForbidden, "forbidden")
	app.assert(t, owner, http.MethodDelete, one, "", http.StatusOK, "")
}
