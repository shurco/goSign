package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/internal/testutil/mailbox"
)

const (
	invitePath  = membersPath + "/invitations"
	previewPath = "/v1/invitations/preview"
	acceptPath  = "/v1/invitations/accept"
)

// tokenBody is a request with the token from the link of an email.
func tokenBody(token string) string { return fmt.Sprintf(`{"token":%q}`, token) }

// invitationToken returns the token of the invitation in the only new email, which must be to the address.
func invitationToken(t *testing.T, m *mailbox.Mailbox, email string) string {
	t.Helper()

	token := m.One(t, strings.ToLower(strings.TrimSpace(email))).Link(t, inviteLink)
	if len(token) != 64 {
		t.Fatalf("token = %q", token)
	}
	return token
}

func inviteBody(email, role string) string { return fmt.Sprintf(`{"email":%q,"role":%q}`, email, role) }

// invite sends an invitation through the API and returns the token from the email.
func (a accessApp) invite(t *testing.T, m *mailbox.Mailbox, sender auth, email, role string) string {
	t.Helper()

	if got := a.send(t, sender, http.MethodPost, invitePath, inviteBody(email, role)); got.status != http.StatusCreated {
		t.Fatalf("invite: %d %s", got.status, got.body)
	}
	return invitationToken(t, m, email)
}

func (a accessApp) accept(t *testing.T, s session, token string) answer {
	t.Helper()
	return a.send(t, s.auth(), http.MethodPost, acceptPath, fmt.Sprintf(`{"token":%q}`, token))
}

func (a accessApp) signUp(t *testing.T, email, invitation string) answer {
	t.Helper()
	return a.send(t, auth{}, http.MethodPost, "/v1/auth/signup", fmt.Sprintf(
		`{"email":%q,"password":"SecureP@ss1","first_name":"New","last_name":"User","invitation_token":%q}`, email, invitation))
}

func assertData(t *testing.T, step string, got answer, key string, want any) {
	t.Helper()

	var data map[string]any
	if err := json.Unmarshal(got.Data, &data); got.status != http.StatusOK || err != nil || data[key] != want {
		t.Errorf("%s: %d %s, want %s = %v", step, got.status, got.body, key, want)
	}
}

// role is the role of the user in the organization, empty if there is none.
func (a accessApp) role(t *testing.T, orgID, email string) string {
	t.Helper()

	var role string
	if err := a.pool.QueryRow(t.Context(), `
		SELECT COALESCE(max(m.role), '') FROM organization_member m JOIN "user" u ON u.id = m.user_id
		WHERE m.organization_id = $1 AND u.email = $2
	`, orgID, email).Scan(&role); err != nil {
		t.Fatalf("read role: %v", err)
	}
	return role
}

// inviteStand is an organization of User1 where nobody else is, and a session of User1 in it.
func inviteStand(t *testing.T) (app accessApp, m *mailbox.Mailbox, org string, owner auth) {
	t.Helper()

	testutil.UseRedis(t)
	app = newAccessApp(t)
	org = app.organization(t, models.OrganizationRoleMember)
	app.exec(t, `DELETE FROM organization_member WHERE organization_id = $1 AND user_id = $2`, org, testutil.User2.ID)
	return app, app.useMail(t), org, as(t, testutil.User1, org)
}

func TestInvite_AcceptExistingUser(t *testing.T) {
	app, mail, org, owner := inviteStand(t)
	token := app.invite(t, mail, owner, " User2@Firmisto.local ", "viewer")

	preview := app.send(t, auth{}, http.MethodPost, previewPath, tokenBody(token))
	for key, want := range map[string]any{
		"organization_name": "Acme", "role": "viewer", "invited_by": testutil.User1.Name, "email": testutil.User2.Email,
	} {
		assertData(t, "preview", preview, key, want)
	}
	for _, secret := range []string{org, testutil.User1.ID, testutil.User1.Email} {
		if strings.Contains(preview.body, secret) {
			t.Errorf("preview shows %s: %s", secret, preview.body)
		}
	}

	app.assert(t, auth{}, http.MethodPost, acceptPath, tokenBody(token), http.StatusUnauthorized, "unauthorized")
	app.assert(t, app.asKey(t, org), http.MethodPost, acceptPath, tokenBody(token), http.StatusForbidden, "forbidden")

	s := app.signIn(t, testutil.User2.Email, user2Password)
	got := app.accept(t, s, token)
	joined := s.with(t, got)
	assertOrganization(t, joined, org)
	assertData(t, "accept", got, "organization_id", org)
	assertData(t, "accept", got, "already_member", false)
	app.assertAlive(t, "new access token", joined)
	assertOrganization(t, sessionFrom(t, app.refresh(t, s.Refresh)), org) // the session has moved
	assertOrganization(t, app.signIn(t, testutil.User2.Email, user2Password), org)
	if role := app.role(t, org, testutil.User2.Email); role != "viewer" {
		t.Errorf("role = %q, want viewer", role)
	}

	assertAnswer(t, "second use", app.accept(t, joined, token), http.StatusNotFound, "invitation_invalid")
	app.assert(t, auth{}, http.MethodPost, previewPath, tokenBody(token), http.StatusNotFound, "invitation_invalid")
}

// Who has become a member in another way keeps the role, and the link stops working.
func TestInvite_AcceptByMember(t *testing.T) {
	app, mail, org, owner := inviteStand(t)
	token := app.invite(t, mail, owner, testutil.User2.Email, "admin")
	app.addMember(t, org, testutil.User2.ID, models.OrganizationRoleViewer)

	got := app.accept(t, issue(t, ""), token)
	assertOrganization(t, sessionFrom(t, got), org)
	assertData(t, "accept", got, "already_member", true)
	if role := app.role(t, org, testutil.User2.Email); role != "viewer" {
		t.Errorf("role = %q, want viewer", role)
	}
	assertAnswer(t, "second use", app.accept(t, issue(t, ""), token), http.StatusNotFound, "invitation_invalid")

	app.assert(t, owner, http.MethodPost, invitePath, inviteBody("USER2@firmisto.local", "admin"), http.StatusConflict, "already_member")
}

func TestInvite_SignUpVerifies(t *testing.T) {
	app, mail, org, owner := inviteStand(t)
	token := app.invite(t, mail, owner, "new@example.com", "member")
	// Email that has stopped working later is no obstacle: the sign-up needs none.
	app.exec(t, `UPDATE setting SET value = value || '{"smtp_host":""}' WHERE key = 'smtp'`)

	assertData(t, "sign-up", app.signUp(t, "New@Example.com", token), "invitation", "accepted")
	assertOrganization(t, app.signIn(t, "New@Example.com", "SecureP@ss1"), org)
	if role := app.role(t, org, "new@example.com"); role != "member" {
		t.Errorf("role = %q, want member", role)
	}
	mail.Up(t)
	if sent := mail.RunIn(t, time.Hour); len(sent) != 0 {
		t.Errorf("sent %+v, want no email", sent)
	}
	app.assert(t, auth{}, http.MethodPost, previewPath, tokenBody(token), http.StatusNotFound, "invitation_invalid")
}

// kelvinEmail has the Kelvin sign, which Unicode turns into the k of another address in lower case.
const kelvinEmail = "mi\u212Ae@example.com"

// Only the address that got the email is proved by the link. With open registration the others sign
// up as anybody does, see TestSignup_InviteOnlyDefault for a closed one.
func TestInvite_SignUpOtherEmail(t *testing.T) {
	app, mail, org, owner := inviteStand(t)
	testutil.OpenRegistration(t, app.pool)
	token := app.invite(t, mail, owner, "new@example.com", "member")
	expired := app.invite(t, mail, owner, "late@example.com", "member")
	app.exec(t, `UPDATE organization_invitation SET expires_at = now() - interval '1 second' WHERE email = 'late@example.com'`)

	for _, tt := range []struct{ email, token, want string }{
		{"other@example.com", token, "invitation_email_mismatch"},
		{"late@example.com", expired, "invitation_invalid"},
		{"unknown@example.com", strings.Repeat("a", 64), "invitation_invalid"},
		{kelvinEmail, app.invite(t, mail, owner, "mike@example.com", "member"), "invitation_email_mismatch"},
	} {
		assertData(t, tt.email, app.signUp(t, tt.email, tt.token), "invitation", tt.want)
		mail.One(t, tt.email).Link(t, verifyLink)
		assertAnswer(t, tt.email, app.trySignIn(t, tt.email, "SecureP@ss1"), http.StatusBadRequest, "email_not_verified")
		if role := app.role(t, org, tt.email); role != "" {
			t.Errorf("%s has become %s", tt.email, role)
		}
	}
	assertData(t, "sign-up without a token", app.signUp(t, "plain@example.com", ""), "invitation", nil)
	app.assert(t, auth{}, http.MethodPost, previewPath, tokenBody(token), http.StatusOK, "")
}

func TestInvite_EmailMismatch(t *testing.T) {
	app, mail, org, owner := inviteStand(t)
	token := app.invite(t, mail, owner, "new@example.com", "member")
	s := issue(t, "")

	before := app.organizationData(t)
	assertAnswer(t, "another address", app.accept(t, s, token), http.StatusForbidden, "invitation_email_mismatch")
	app.assertAlive(t, "the session", s)
	if app.organizationData(t) != before {
		t.Error("a refused invitation changed the data")
	}

	app.exec(t, `UPDATE "user" SET email = $2 WHERE id = $1`, testutil.User2.ID, kelvinEmail)
	mike := app.invite(t, mail, owner, "mike@example.com", "member")
	assertAnswer(t, "Kelvin sign", app.accept(t, s, mike), http.StatusForbidden, "invitation_email_mismatch")
	before = app.organizationData(t)
	assertAnswer(t, "unknown token", app.accept(t, s, "abc"), http.StatusNotFound, "invitation_invalid")
	if app.organizationData(t) != before {
		t.Error("a refused invitation changed the data")
	}

	app.exec(t, `UPDATE organization SET archived_at = now() WHERE id = $1`, org)
	assertAnswer(t, "archived organization", app.accept(t, s, token), http.StatusNotFound, "invitation_invalid")
}

// The address is unique in an organization, but it can be invited again at any time.
func TestInvite_Reinvite(t *testing.T) {
	for name, before := range map[string]func(t *testing.T, app accessApp, org, token string, owner auth){
		"pending": func(t *testing.T, app accessApp, _, _ string, _ auth) {
			app.exec(t, `UPDATE job SET created_at = created_at - interval '61 seconds'`) // sooner it is a double click
		},
		"expired": func(t *testing.T, app accessApp, _, _ string, _ auth) {
			app.exec(t, `UPDATE organization_invitation SET expires_at = now() - interval '1 day'`)
		},
		"revoked": func(t *testing.T, app accessApp, _, _ string, owner auth) {
			var id string
			if err := app.pool.QueryRow(t.Context(), `SELECT id FROM organization_invitation`).Scan(&id); err != nil {
				t.Fatalf("read invitation: %v", err)
			}
			app.assert(t, owner, http.MethodDelete, invitePath+"/"+id, "", http.StatusOK, "")
			app.assert(t, owner, http.MethodDelete, invitePath+"/"+id, "", http.StatusNotFound, "not_found")
		},
		"removed": func(t *testing.T, app accessApp, org, token string, owner auth) {
			sessionFrom(t, app.accept(t, issue(t, ""), token))
			app.assert(t, owner, http.MethodDelete, membersPath+"/"+app.memberID(t, org, testutil.User2.ID), "", http.StatusOK, "")
		},
	} {
		t.Run(name, func(t *testing.T) {
			app, mail, org, owner := inviteStand(t)
			old := app.invite(t, mail, owner, testutil.User2.Email, "admin")
			before(t, app, org, old, owner)

			token := app.invite(t, mail, owner, "USER2@firmisto.local", "viewer")
			assertAnswer(t, "old link", app.accept(t, issue(t, ""), old), http.StatusNotFound, "invitation_invalid")
			if list := app.send(t, owner, http.MethodGet, invitePath, ""); strings.Count(list.body, testutil.User2.Email) != 1 {
				t.Errorf("invitations: %s, want one", list.body)
			}
			assertOrganization(t, sessionFrom(t, app.accept(t, issue(t, ""), token)), org)
			if role := app.role(t, org, testutil.User2.Email); role != "viewer" {
				t.Errorf("role = %q, want viewer", role)
			}
		})
	}
}

func TestInvite_ConcurrentAccept(t *testing.T) {
	app, mail, org, owner := inviteStand(t)
	token := app.invite(t, mail, owner, testutil.User2.Email, "member")
	s := issue(t, "")

	// All of them are past the check of the invitation when the first one may go on.
	const requests = 3
	release := app.holdUntilWaiting(t, `SELECT 1 FROM organization WHERE id = $1 FOR NO KEY UPDATE`, org)
	go release(requests)
	if won := atOnce(requests, func(int) int { return app.accept(t, s, token).status }); won != 1 {
		t.Errorf("%d requests have accepted one invitation, want 1", won)
	}
}

// What happens to the invitation at the same moment wins if it is first.
func TestInvite_ChangedDuringAccept(t *testing.T) {
	for name, change := range map[string]string{
		"organization archived": `UPDATE organization SET archived_at = now() WHERE id = $1`,
		"invitation revoked":    `DELETE FROM organization_invitation WHERE organization_id = $1`,
		"invited again":         `UPDATE organization_invitation SET token_hash = 'new' WHERE organization_id = $1`,
		// With the lock of a removal: the first query of the accept has seen the inviter.
		"inviter removed": `WITH locked AS (SELECT id FROM organization WHERE id = $1 FOR NO KEY UPDATE)
			DELETE FROM organization_member WHERE organization_id IN (SELECT id FROM locked)`,
	} {
		t.Run(name, func(t *testing.T) {
			app, mail, org, owner := inviteStand(t)
			token := app.invite(t, mail, owner, testutil.User2.Email, "member")
			s := issue(t, "")

			release := app.holdUntilWaiting(t, change, org)
			go release(1)
			assertAnswer(t, "accept", app.accept(t, s, token), http.StatusNotFound, "invitation_invalid")
			if role := app.role(t, org, testutil.User2.Email); role != "" {
				t.Errorf("the person has become %s", role)
			}
		})
		t.Run(name+", closed sign-up", func(t *testing.T) {
			app, mail, org, owner := inviteStand(t)
			token := app.invite(t, mail, owner, "new@example.com", "member")

			release := app.holdUntilWaiting(t, change, org)
			go release(1)
			assertAnswer(t, "sign-up", app.signUp(t, "new@example.com", token), http.StatusForbidden, "invitation_invalid")
			app.assertNoUser(t, "new@example.com")
		})
		t.Run(name+", sign-up", func(t *testing.T) {
			app, mail, org, owner := inviteStand(t)
			testutil.OpenRegistration(t, app.pool)
			token := app.invite(t, mail, owner, "new@example.com", "member")

			release := app.holdUntilWaiting(t, change, org)
			go release(1)
			assertData(t, "sign-up", app.signUp(t, "new@example.com", token), "invitation", "invitation_invalid")
			assertAnswer(t, "sign-in", app.trySignIn(t, "new@example.com", "SecureP@ss1"), http.StatusBadRequest, "email_not_verified")
			if role := app.role(t, org, "new@example.com"); role != "" {
				t.Errorf("the person has become %s", role)
			}
		})
	}
}

// The person is a member even if no session can be made for them. The link is used up, so an
// error would send them to a retry that cannot work.
func TestInvite_AcceptWithoutSession(t *testing.T) {
	app, mail, org, owner := inviteStand(t)
	token := app.invite(t, mail, owner, testutil.User2.Email, "member")
	s := issue(t, "")
	app.exec(t, `CREATE FUNCTION refuse_switch() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RAISE EXCEPTION ''no switch''; END'`)
	app.exec(t, `CREATE TRIGGER refuse_switch BEFORE UPDATE OF organization_id ON session FOR EACH ROW EXECUTE FUNCTION refuse_switch()`)

	got := app.accept(t, s, token)
	assertData(t, "accept", got, "organization_id", org)
	assertData(t, "accept", got, "access_token", nil)
	if role := app.role(t, org, testutil.User2.Email); role != "member" {
		t.Errorf("role = %q, want member", role)
	}
	app.exec(t, `DROP TRIGGER refuse_switch ON session`)
	app.assertAlive(t, "the session as it was", s)
	assertOrganization(t, app.signIn(t, testutil.User2.Email, user2Password), org)
}

// holdUntilWaiting runs the statement in a transaction. The returned function commits it when
// that many queries of the app wait for its locks.
func (a accessApp) holdUntilWaiting(t *testing.T, statement string, args ...any) (release func(queries int)) {
	t.Helper()

	tx, err := a.pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.Exec(t.Context(), statement, args...); err != nil {
		t.Fatalf("hold: %v", err)
	}

	return func(queries int) {
		defer func() {
			if err := tx.Commit(context.Background()); err != nil {
				t.Errorf("commit: %v", err)
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var waiting int // read outside tx, where the activity stays as it was at the first read
		for ; ; time.Sleep(10 * time.Millisecond) {
			err := a.pool.QueryRow(ctx, `
				SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'
			`).Scan(&waiting)
			if err != nil {
				t.Errorf("%d queries wait for the lock, want %d: %v", waiting, queries, err)
				return
			}
			if waiting == queries {
				return
			}
		}
	}
}

func TestInvite_NotSent(t *testing.T) {
	testutil.UseRedis(t)
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	owner := as(t, testutil.User1, org)
	body := inviteBody("new@example.com", "member")
	before := app.data(t, "")

	app.assert(t, owner, http.MethodPost, invitePath, body, http.StatusServiceUnavailable, "email_not_configured")
	app.assertUnchanged(t, "an invitation without a mail server", "", before)
	mail := app.useMail(t)
	before = app.data(t, "")
	for _, bad := range []string{`{`, `{}`, inviteBody("new", "member"), inviteBody("new@example.com", "owner"), inviteBody("new@example.com", "boss")} {
		app.assert(t, owner, http.MethodPost, invitePath, bad, http.StatusBadRequest, "validation_failed")
	}
	app.assertUnchanged(t, "refused invitations", "", before)

	// The link that was sent before goes on working until the next one is delivered.
	old := app.invite(t, mail, owner, "new@example.com", "member")
	app.exec(t, `UPDATE job SET created_at = created_at - interval '61 seconds'`)
	mail.Down(t)
	app.assert(t, owner, http.MethodPost, invitePath, body, http.StatusCreated, "")
	if sent := mail.Run(t); len(sent) != 0 {
		t.Fatalf("sent %+v without a mail server", sent)
	}
	app.assert(t, auth{}, http.MethodPost, previewPath, tokenBody(old), http.StatusOK, "")
	mail.Up(t)
	sent := mail.RunIn(t, time.Minute)
	if len(sent) != 1 {
		t.Fatalf("emails = %+v, want one", sent)
	}
	app.assert(t, auth{}, http.MethodPost, previewPath, tokenBody(old), http.StatusNotFound, "invitation_invalid")
	app.assert(t, auth{}, http.MethodPost, previewPath, tokenBody(sent[0].Link(t, inviteLink)), http.StatusOK, "")
}

// A double click is one email, and the invitation of the second click still has its job.
func TestInvite_DoubleClick(t *testing.T) {
	app, mail, _, owner := inviteStand(t)
	for _, role := range []string{"member", "viewer"} {
		app.assert(t, owner, http.MethodPost, invitePath, inviteBody("new@example.com", role), http.StatusCreated, "")
	}
	token := invitationToken(t, mail, "new@example.com")
	app.assert(t, owner, http.MethodPost, invitePath, inviteBody("new@example.com", "viewer"), http.StatusCreated, "")
	if sent := mail.Run(t); len(sent) != 0 {
		t.Errorf("sent %+v again", sent)
	}
	assertData(t, "the link", app.send(t, auth{}, http.MethodPost, previewPath, tokenBody(token)), "role", "viewer")
}

// The email proves who owns the address, so nothing but the email may have the token.
func TestInvite_TokenNeverReturned(t *testing.T) {
	app, mail, _, owner := inviteStand(t)
	body := inviteBody("new@example.com", "member")
	answers := map[string]answer{"invite": app.send(t, owner, http.MethodPost, invitePath, body)}
	token := invitationToken(t, mail, "new@example.com")
	answers["list"] = app.send(t, owner, http.MethodGet, invitePath, "")
	answers["members"] = app.send(t, owner, http.MethodGet, membersPath, "")
	answers["preview"] = app.send(t, auth{}, http.MethodPost, previewPath, tokenBody(token))
	answers["wrong address"] = app.accept(t, issue(t, ""), token)
	answers["sign-up"] = app.signUp(t, "new@example.com", token)
	answers["used"] = app.send(t, auth{}, http.MethodPost, previewPath, tokenBody(token))
	for name, got := range answers {
		if strings.Contains(got.body, token) || strings.Contains(got.body, "token") {
			t.Errorf("%s: the answer has a token: %s", name, got.body)
		}
	}
	app.assertUnchanged(t, "the open token in the database", token, map[string]string{})
}
