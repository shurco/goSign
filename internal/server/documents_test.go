package server

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
)

// Every member sees the documents of colleagues and keys.
func TestDocuments_TeammateSees(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	owner, key := as(t, testutil.User1, org), app.asKey(t, org)
	template := app.newSignable(t, owner)
	documents := map[string]string{"owner": app.newDocument(t, owner, template, 1).ID, "key": app.newDocument(t, key, template, 1).ID}

	for name, sender := range map[string]auth{"viewer": as(t, testutil.User2, org), "key": key} {
		list := app.send(t, sender, http.MethodGet, "/v1/signing-links", "")
		for author, id := range documents {
			if !strings.Contains(list.body, id) {
				t.Errorf("%s: list: %d %s, want the document of %s", name, list.status, list.body, author)
			}
			app.assert(t, sender, http.MethodGet, "/v1/signing-links/"+id, "", http.StatusOK, "")
			// 409: found, but nobody has signed yet.
			app.assert(t, sender, http.MethodGet, "/v1/signing-links/"+id+"/document", "", http.StatusConflict, "file_not_ready")
		}
	}
	if home := app.send(t, as(t, testutil.User1, ""), http.MethodGet, "/v1/signing-links", ""); !strings.Contains(home.body, `"items":[]`) {
		t.Errorf("the author at home: %s, want no documents of the organization", home.body)
	}
}

// The slug is all that a person needs to sign, so only those who may create documents get it.
func TestDocuments_ViewerGetsNoSigningLinks(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	owner := as(t, testutil.User1, org)
	doc := app.newDocument(t, owner, app.newSignable(t, owner), 1)
	old := app.oldDocument(t, models.SigningModeParallel)
	app.exec(t, `UPDATE submission SET organization_id = $1`, org)

	routes := []struct {
		path, slug string
		hasSlug    bool // for those who may write documents
	}{
		{"/v1/signing-links", doc.Links[0].Slug, true},
		{"/v1/signing-links/" + doc.ID, doc.Links[0].Slug, true},
		{"/v1/submitters/" + old.Links[0].ID, old.Links[0].Slug, true},
		{"/v1/submissions/" + old.ID, old.Links[0].Slug, false},
		{"/v1/events", doc.Links[0].Slug, false},
		{"/v1/stats", doc.Links[0].Slug, false},
	}
	assert := func(name string, sender auth, writer bool) {
		t.Helper()
		for _, r := range routes {
			got := app.send(t, sender, http.MethodGet, r.path, "")
			if got.status != http.StatusOK || strings.Contains(got.body, r.slug) != (writer && r.hasSlug) {
				t.Errorf("%s: GET %s: %d %s, want the slug = %t", name, r.path, got.status, got.body, writer && r.hasSlug)
			}
			if !writer {
				for _, field := range []string{`"slug"`, `"links"`, `"direct_url"`} {
					if strings.Contains(got.body, field) {
						t.Errorf("%s: GET %s has the field %s", name, r.path, field)
					}
				}
			}
		}
	}

	user := as(t, testutil.User2, org)
	assert("viewer", user, false)
	app.exec(t, `UPDATE organization_member SET role = 'member' WHERE organization_id = $1 AND user_id = $2`, org, testutil.User2.ID)
	assert("member", user, true)
	assert("key", app.asKey(t, org), true)
}

func TestDocuments_KeyGetsFinishedPDF(t *testing.T) {
	app := appWithFiles(t)
	doc := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)
	app.signAll(t, doc)

	path := "/v1/signing-links/" + doc.ID + "/document"
	assertQR(t, "own key", app.send(t, app.asKey(t, testutil.AdminUser.OrganizationID), http.MethodGet, path, ""), doc.ID)
	app.assert(t, app.asKey(t, testutil.User1.OrganizationID), http.MethodGet, path, "", http.StatusNotFound, "not_found")
}

// Only the signer signs or declines, through the public link.
func TestSubmitters_OthersCannotSign(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	doc := app.oldDocument(t, models.SigningModeParallel)

	senders := map[string]auth{"member": admin, "key": app.asKey(t, testutil.AdminUser.OrganizationID)}
	before := app.documentData(t)
	for name, sender := range senders {
		for _, action := range []string{"complete", "decline"} {
			body := `{"submitter_id":"` + doc.Links[0].ID + `","reason":"no","fields":{"a":"b"}}`
			if got := app.send(t, sender, http.MethodPost, "/v1/submitters/"+action, body); got.status != http.StatusNotFound || got.Code != "not_found" {
				t.Errorf("%s: %s: %d %s, want 404", name, action, got.status, got.body)
			}
		}
	}
	if app.documentData(t) != before {
		t.Error("the signer was changed")
	}
}

func TestDocuments_ActionsStoreEvents(t *testing.T) {
	app := newAccessApp(t)
	mail := app.useMail(t)
	admin := as(t, testutil.AdminUser, "")
	doc := app.oldDocument(t, models.SigningModeSequential)

	app.assert(t, admin, http.MethodPost, "/v1/submissions/send", sendBody(doc), http.StatusOK, "")
	app.assert(t, admin, http.MethodPost, "/v1/submitters/resend", resendBody(doc.Links[1]), http.StatusOK, "")
	mail.Run(t)
	app.assert(t, admin, http.MethodPost, "/v1/submissions/expire", sendBody(doc), http.StatusOK, "")
	for _, status := range []string{"completed", "declined"} {
		app.exec(t, `UPDATE submitter SET status = $2 WHERE id = $1`, doc.Links[1].ID, status)
		app.assert(t, admin, http.MethodPost, "/v1/submitters/resend", resendBody(doc.Links[1]), http.StatusConflict, "document_closed")
	}

	want := []string{
		"submission.expired submission " + doc.ID,
		"submitter.sent submitter " + doc.Links[0].ID, // the first signer: the order is sequential
		"submitter.sent submitter " + doc.Links[1].ID,
	}
	slices.Sort(want)
	if got := app.events(t); !slices.Equal(got, want) {
		t.Errorf("events = %q, want %q", got, want)
	}
}

// A signer types the email of a user. The document stays without an author and in its organization.
func TestPublicSign_DoesNotReassignOwner(t *testing.T) {
	app := newAccessApp(t)
	org := testutil.User1.OrganizationID
	key := app.asKey(t, org)
	template := app.newSignable(t, key)

	for _, last := range []string{"complete", "decline"} {
		doc := app.newDocument(t, key, template, 1)
		path := "/v1/public/sign/" + doc.Links[0].Slug
		app.assert(t, auth{}, http.MethodPost, path+"/open", "", http.StatusOK, "")
		app.assert(t, auth{}, http.MethodPost, path+"/update", `{"name":"Signer","email":"`+testutil.User2.Email+`"}`, http.StatusOK, "")
		if got := app.sign(t, doc.Links[0].Slug, last); got.status != http.StatusOK {
			t.Errorf("%s: %d %s", last, got.status, got.body)
		}

		var kept bool
		err := app.pool.QueryRow(t.Context(), `
			SELECT d.created_by IS NULL AND d.organization_id = $2 AND s.email = $3
			FROM document d JOIN signer s ON s.document_id = d.id WHERE d.id = $1
		`, doc.ID, org, testutil.User2.Email).Scan(&kept)
		if err != nil || !kept {
			t.Errorf("%s: without an author, in the organization, with the email = %t, %v", last, kept, err)
		}
	}
}

func TestBulkCreate_ForeignTemplate(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	archived := app.newSignable(t, user)
	app.exec(t, `UPDATE template SET archived_at = now() WHERE id = $1`, archived)
	before := app.documentData(t)

	for name, sender := range map[string]auth{"user": user, "key": app.asKey(t, testutil.User1.OrganizationID)} {
		for object, template := range map[string]string{
			"foreign": fixtureTemplate, "archived": archived, "missing": uuid.NewString(), "not an id": "abc",
		} {
			body := `{"template_id":"` + template + `","submitters":[{"name":"A"},{"name":"B"}]}`
			if got := app.send(t, sender, http.MethodPost, "/v1/submissions/bulk", body); got.status != http.StatusNotFound || got.Code != "not_found" {
				t.Errorf("%s, %s: %d %s, want 404", name, object, got.status, got.body)
			}
		}
	}
	if app.documentData(t) != before {
		t.Error("a refused request left rows")
	}
}

func TestBulkCreate_KeepsAuthor(t *testing.T) {
	for name, author := range map[string]string{"user": testutil.AdminUser.ID, "key": ""} {
		t.Run(name, func(t *testing.T) {
			app := newAccessApp(t)
			sender := as(t, testutil.AdminUser, "")
			if author == "" {
				sender = app.asKey(t, testutil.AdminUser.OrganizationID)
			}
			body := fmt.Sprintf(`{"template_id":%q,"submitters":[{"name":"A"},{"name":"B"}]}`, fixtureTemplate)
			app.assert(t, sender, http.MethodPost, "/v1/submissions/bulk", body, http.StatusOK, "")

			var documents int
			err := app.pool.QueryRow(t.Context(), `
				SELECT count(*) FROM submission d
				JOIN event e ON e.resource_id = d.id AND e.type = 'submission.created' AND e.actor_id IS NOT DISTINCT FROM d.created_by_user_id
				WHERE COALESCE(d.created_by_user_id::text, '') = $1 AND d.organization_id = $2
			`, author, testutil.AdminUser.OrganizationID).Scan(&documents)
			if err != nil || documents != 2 {
				t.Errorf("documents with the author and the event = %d, %v, want 2", documents, err)
			}
		})
	}
}
