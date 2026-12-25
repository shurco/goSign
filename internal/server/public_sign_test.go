package server

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/testutil"
)

const signBody = `{"name":"Signer","email":"signer@example.com","fields":{"a":"b"},"reason":"no"}`

func (a accessApp) sign(t *testing.T, slug, action string) answer {
	t.Helper()

	return a.send(t, auth{}, http.MethodPost, "/v1/public/sign/"+slug+"/"+action, signBody)
}

// signerData is what a signer can change: the signers and their events.
func (a accessApp) signerData(t *testing.T) string {
	t.Helper()

	var data string
	err := a.pool.QueryRow(t.Context(), `
		SELECT concat_ws(E'\n',
			(SELECT string_agg(s::text, E'\n' ORDER BY id) FROM submitter s),
			(SELECT string_agg(e::text, E'\n' ORDER BY id) FROM event e))
	`).Scan(&data)
	if err != nil {
		t.Fatalf("read signers: %v", err)
	}
	return data
}

// The finished PDF has the slug of a signer in its QR code, so anybody who holds it could decline.
func TestPublicSign_DeclineAfterComplete(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	slug := app.newDocument(t, user, app.newSignable(t, user), 1).Links[0].Slug
	if got := app.sign(t, slug, "complete"); got.status != http.StatusOK {
		t.Fatalf("complete: %d %s", got.status, got.body)
	}
	before := app.signerData(t)

	if got := app.sign(t, slug, "decline"); got.status != http.StatusConflict {
		t.Errorf("decline: %d %s, want 409", got.status, got.body)
	}
	if app.signerData(t) != before {
		t.Error("the signature was changed")
	}
}

func TestPublicSign_Finished(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	for name, finish := range map[string]func(t *testing.T, doc document){
		"signer completed": func(t *testing.T, doc document) { app.sign(t, doc.Links[0].Slug, "complete") },
		"signer declined":  func(t *testing.T, doc document) { app.sign(t, doc.Links[0].Slug, "decline") },
		"another declined": func(t *testing.T, doc document) { app.sign(t, doc.Links[1].Slug, "decline") },
		"document expired": func(t *testing.T, doc document) {
			app.assert(t, admin, http.MethodPost, "/v1/submissions/expire", `{"submission_id":"`+doc.ID+`"}`, http.StatusOK, "")
		},
	} {
		t.Run(name, func(t *testing.T) {
			doc := app.newDocument(t, admin, fixtureTemplate, 3)
			finish(t, doc)
			before := app.signerData(t)
			for _, action := range []string{"complete", "decline", "update"} {
				if got := app.sign(t, doc.Links[0].Slug, action); got.status != http.StatusConflict {
					t.Errorf("%s: %d %s, want 409", action, got.status, got.body)
				}
			}
			if app.signerData(t) != before {
				t.Error("a refused request changed a signer or an event")
			}
		})
	}
}

// The slug is printed on the finished document. Who holds the paper sees no more than the paper
// shows, and leaves no trace in the history.
func TestPublicSign_FinishedPage(t *testing.T) {
	app := newAccessApp(t)
	doc := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)
	app.exec(t, `UPDATE submitter SET phone = '+15550100', email = 'signer@example.com'`)

	for i, last := range []struct{ action, document string }{{"complete", "in_progress"}, {"decline", "declined"}, {"", "declined"}} {
		slug := doc.Links[i].Slug
		if last.action != "" {
			app.sign(t, slug, last.action)
		}
		before := app.signerData(t)
		if got := app.send(t, auth{}, http.MethodPost, "/v1/public/sign/"+slug+"/open", "", "X-Forwarded-For", "203.0.113.9"); got.status != http.StatusOK {
			t.Errorf("signer %d: open: %d %s, want 200", i, got.status, got.body)
		}
		if app.signerData(t) != before {
			t.Errorf("signer %d: open changed the signer or the history", i)
		}

		got := app.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+slug, "")
		var page struct {
			Template  map[string]any `json:"template"`
			Submitter map[string]any `json:"submitter"`
			Status    string         `json:"submission_status"`
		}
		if err := json.Unmarshal(got.Data, &page); err != nil || got.status != http.StatusOK {
			t.Fatalf("signer %d: %d %s", i, got.status, got.body)
		}
		if page.Template["name"] != "Example Template" || page.Submitter["name"] != "Signer" || page.Status != last.document {
			t.Errorf("signer %d: %s, want the names and the status %s", i, got.body, last.document)
		}
		for _, secret := range []string{"+15550100", "signer@example.com", "attachment_id", "preview_images", `"areas"`, doc.ID} {
			if strings.Contains(got.body, secret) {
				t.Errorf("signer %d: the page has %s", i, secret)
			}
		}
	}
}

// Every action writes the address of the client into the history, and the header counts only from
// a trusted proxy. app.Test sends from 0.0.0.0.
func TestPublicSign_ForwardedFor(t *testing.T) {
	d := testDeps(t)
	admin := as(t, testutil.AdminUser, "")
	proxy := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/32")}

	for _, tt := range []struct {
		trusted      []netip.Prefix
		header, want string
	}{
		{nil, "203.0.113.9", "0.0.0.0"},
		{proxy, "203.0.113.9", "203.0.113.9"},
		{proxy, "6.6.6.6, 203.0.113.9", "203.0.113.9"},
		{proxy, "'", "0.0.0.0"},
	} {
		d.cfg.TrustedProxies = tt.trusted
		app := accessApp{App: newApp(d), pool: d.pool, notifications: d.notifications}
		app.exec(t, `DELETE FROM event`)

		body := `{"template_id":"` + fixtureTemplate + `","submitters":[{"name":"A"},{"name":"B"},{"name":"C"}]}`
		created := app.send(t, admin, http.MethodPost, "/v1/signing-links", body, "X-Forwarded-For", tt.header)
		var doc document
		if err := json.Unmarshal(created.Data, &doc); err != nil || created.status != http.StatusCreated {
			t.Fatalf("%q: create: %d %s, want 201", tt.header, created.status, created.body)
		}
		for i, action := range []string{"open", "complete", "decline"} {
			path := "/v1/public/sign/" + doc.Links[i].Slug + "/" + action
			if got := app.send(t, auth{}, http.MethodPost, path, signBody, "X-Forwarded-For", tt.header); got.status != http.StatusOK {
				t.Errorf("%q: %s: %d %s, want 200", tt.header, action, got.status, got.body)
			}
		}

		var events, right int
		err := app.pool.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE ip = $1::inet) FROM event`, tt.want).Scan(&events, &right)
		if err != nil || events != 4 || right != 4 {
			t.Errorf("%q: %d of %d events have the address %s, %v, want 4 of 4", tt.header, right, events, tt.want, err)
		}
	}
}

// The refusal must not stop the others.
func TestPublicSign_OthersGoOn(t *testing.T) {
	app := newAccessApp(t)
	doc := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)

	for i, action := range []string{"complete", "complete", "decline"} {
		for _, step := range []string{"open", "update", action} {
			if got := app.sign(t, doc.Links[i].Slug, step); got.status != http.StatusOK {
				t.Errorf("signer %d: %s: %d %s, want 200", i, step, got.status, got.body)
			}
		}
	}
	for _, action := range []string{"complete", "decline", "update"} {
		if got := app.sign(t, uuid.NewString(), action); got.status != http.StatusNotFound {
			t.Errorf("unknown signer: %s: %d %s, want 404", action, got.status, got.body)
		}
	}
}

func TestPublicSign_CompleteAndDeclineAtOnce(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	for range 10 {
		signer := app.newDocument(t, admin, fixtureTemplate, 3).Links[0]
		var conflicts atomic.Int32
		won := atOnce(6, func(i int) int {
			action := []string{"complete", "decline"}[i%2]
			got := app.sign(t, signer.Slug, action)
			if got.status == http.StatusConflict {
				conflicts.Add(1)
			}
			return got.status
		})

		var consistent bool
		err := app.pool.QueryRow(t.Context(), `
			SELECT count(*) = 1 AND bool_and(e.type = 'submitter.' || s.status) AND bool_and((s.completed_at IS NULL) <> (s.declined_at IS NULL))
			FROM submitter s JOIN event e ON e.metadata_json->>'submitter_id' = s.id::text
			WHERE s.id = $1
		`, signer.ID).Scan(&consistent)
		if won != 1 || conflicts.Load() != 5 || err != nil || !consistent {
			t.Fatalf("winners = %d, refused = %d, one event of the final status = %t, %v", won, conflicts.Load(), consistent, err)
		}
	}
}
