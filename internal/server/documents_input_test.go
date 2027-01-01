package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/testutil"
)

// A new document can be signed for 30 days if its sender says nothing, and for good if they say null.
func TestCreateDocument_Deadline(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	template := app.newSignable(t, user)

	for name, tc := range map[string]struct {
		field string
		after time.Duration // zero: no deadline
	}{
		"nothing": {"", 30 * 24 * time.Hour},
		"null":    {`,"expires_at":null`, 0},
		"own":     {`,"expires_at":"` + time.Now().Add(48*time.Hour).Format(time.RFC3339) + `"`, 48 * time.Hour},
	} {
		body := `{"template_id":"` + template + `","signers":[` + linkSigner("first", "") + `]` + tc.field + `}`
		doc := paperFrom(t, app.send(t, user, http.MethodPost, "/v1/documents", body), http.StatusCreated)
		if tc.after == 0 {
			if doc.ExpiresAt != nil {
				t.Errorf("%s: expires_at = %s, want none", name, *doc.ExpiresAt)
			}
			continue
		}
		if doc.ExpiresAt == nil {
			t.Errorf("%s: no deadline", name)
			continue
		}
		at, err := time.Parse(time.RFC3339, *doc.ExpiresAt)
		if off := time.Until(at) - tc.after; err != nil || off.Abs() > time.Minute {
			t.Errorf("%s: expires_at = %s, %v, want %s from now", name, *doc.ExpiresAt, err, tc.after)
		}
	}
}

// Only the delivery link has signing_url, only in the answer to the creation, and the journal has it.
func TestCreateDocument_SigningURL(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	app.useMail(t)
	user := as(t, testutil.User1, "")
	template := app.newContract(t, user, "ann", "bob")
	body := `{"template_id":"` + template + `","send":true,"signers":[` + linkSigner("ann", "") + `,` + mailSigner("bob") + `]}`

	got := app.send(t, user, http.MethodPost, "/v1/documents", body)
	doc := createdFrom(t, got)

	for _, signer := range doc.Links {
		if (signer.SigningURL != "") != (signer.Delivery == "link") {
			t.Errorf("signer = %+v, want a link only for the delivery link", signer)
		}
	}
	if read := app.send(t, user, http.MethodGet, "/v1/documents/"+doc.ID, ""); strings.Contains(read.body, "signing_url") {
		t.Errorf("read = %s, want no link", read.body)
	}
	var issued int
	err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM document_event WHERE document_id = $1 AND type = 'signer.link_issued'`, doc.ID).Scan(&issued)
	if err != nil || issued != 1 {
		t.Errorf("signer.link_issued = %d, %v, want 1", issued, err)
	}
	draft := createdFrom(t, app.send(t, user, http.MethodPost, "/v1/documents",
		`{"template_id":"`+template+`","signers":[`+linkSigner("ann", "")+`]}`))
	if draft.Links[0].SigningURL != "" {
		t.Errorf("draft = %+v, want no link before it is sent", draft.Links)
	}
}

// values fill the fields in advance, and what a program says about its document is kept.
func TestCreateDocument_ValuesAndOwnData(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	template := app.newContract(t, user, "ann")
	body := `{"template_id":"` + template + `","name":"Lease","signers":[{"role":"ann","order":1,"delivery":"link"}],
		"values":{"field-ann":"Riga"},"external_id":"crm-7","metadata":{"deal":7}}`

	doc := createdFrom(t, app.send(t, user, http.MethodPost, "/v1/documents", body))

	defaultOf := func(doc created) any {
		var form struct {
			Fields []struct {
				Default any `json:"default"`
			} `json:"fields"`
		}
		if err := json.Unmarshal(doc.Fields, &form); err != nil || len(form.Fields) != 1 {
			t.Fatalf("form = %s, %v", doc.Fields, err)
		}
		return form.Fields[0].Default
	}
	if doc.TemplateID == nil || defaultOf(doc) != "Riga" || doc.Title != "Lease" {
		t.Errorf("document = %+v, want the template and the value", doc)
	}
	if doc.ExternalID != "crm-7" || doc.Metadata["deal"] != 7.0 {
		t.Errorf("own data = %q %v", doc.ExternalID, doc.Metadata)
	}

	patched := app.send(t, user, http.MethodPatch, "/v1/documents/"+doc.ID, `{"template_id":"`+template+`","message":"Hello"}`)
	var after created
	if err := json.Unmarshal(patched.Data, &after); err != nil || patched.status != http.StatusOK {
		t.Fatalf("patch: %d %s", patched.status, patched.body)
	}
	if defaultOf(after) != "Riga" || !strings.Contains(patched.body, `"template_id":"`+template+`"`) ||
		!strings.Contains(patched.body, `"external_id":"crm-7"`) {
		t.Errorf("after a change: %s, want the value, the template and the data", patched.body)
	}

	app.nothingStored(t, func() {
		got := app.send(t, user, http.MethodPost, "/v1/documents", strings.Replace(body, "field-ann", "nobody", 1))
		assertAnswer(t, "unknown value", got, http.StatusUnprocessableEntity, "fields_invalid")
		if !strings.Contains(got.body, `"values.nobody":`) {
			t.Errorf("unknown value: %s", got.body)
		}
	})
}
