package server

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/testutil"
)

// A reader of a finished document could decline it, if a signature were not the end.
func TestPublicSign_DeclineAfterComplete(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	doc := app.newDocument(t, user, app.newSignable(t, user), 1)
	app.signAll(t, doc)
	before := app.documentData(t)

	assertAnswer(t, "decline", app.sign(t, doc.Links[0].Slug, "decline"), http.StatusConflict, "completed")
	if app.documentData(t) != before {
		t.Error("the signature was changed")
	}
}

func TestPublicSign_Finished(t *testing.T) {
	useFixturePages(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	for name, end := range map[string]struct {
		finish func(t *testing.T, doc document)
		status int
	}{
		"signer completed": {func(t *testing.T, doc document) { app.sign(t, doc.Links[0].Slug, "complete") }, http.StatusConflict},
		"signer declined":  {func(t *testing.T, doc document) { app.sign(t, doc.Links[0].Slug, "decline") }, http.StatusConflict},
		"another declined": {func(t *testing.T, doc document) { app.sign(t, doc.Links[1].Slug, "decline") }, http.StatusConflict},
		"document voided": {func(t *testing.T, doc document) {
			app.assert(t, admin, http.MethodPost, "/v1/documents/"+doc.ID+"/void", `{"reason":"mistake"}`, http.StatusOK, "")
		}, http.StatusGone},
	} {
		t.Run(name, func(t *testing.T) {
			doc := app.newDocument(t, admin, fixtureTemplate, 3)
			end.finish(t, doc)
			before := app.documentData(t)
			for _, action := range []string{"open", "decline", "update"} {
				if got := app.sign(t, doc.Links[0].Slug, action); got.status != end.status {
					t.Errorf("%s: %d %s, want %d", action, got.status, got.body, end.status)
				}
			}
			// The same answers would be the repetition of a request whose answer was lost.
			other := app.send(t, auth{}, http.MethodPost, "/v1/public/sign/"+doc.Links[0].Slug+"/complete", `{"fields":{"a":"b"}}`)
			if other.status != end.status {
				t.Errorf("complete: %d %s, want %d", other.status, other.body, end.status)
			}
			if app.documentData(t) != before {
				t.Error("a refused request changed the document")
			}
		})
	}
}

// Who holds an old paper with the link sees no more than the paper shows, and leaves no trace in the
// history.
func TestPublicSign_FinishedPage(t *testing.T) {
	useFixturePages(t)
	app := newAccessApp(t)
	doc := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)
	app.exec(t, `UPDATE signer SET phone = '+15550100', email = 'signer@example.com'`)

	for i, last := range []struct{ action, document string }{{"complete", "in_progress"}, {"decline", "declined"}, {"", "declined"}} {
		slug := doc.Links[i].Slug
		if last.action != "" {
			app.sign(t, slug, last.action)
		}
		before := app.documentData(t)
		app.sign(t, slug, "open", "X-Forwarded-For", "203.0.113.9")
		if app.documentData(t) != before {
			t.Errorf("signer %d: open changed the signer or the history", i)
		}

		page := app.oldPage(t, slug)
		if page.Template["name"] != "Example Template" || page.Submitter["name"] != "Signer" || page.Status != last.document {
			t.Errorf("signer %d: %+v, want the names and the status %s", i, page, last.document)
		}
		body := app.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+slug, "").body
		for _, secret := range []string{"+15550100", "signer@example.com", "attachment_id", "preview_images", `"areas"`, `"consent"`, doc.ID} {
			if strings.Contains(body, secret) {
				t.Errorf("signer %d: the page has %s", i, secret)
			}
		}
	}
}

// The page tells a signer who comes too early or too late what has happened.
func TestPublicSign_NotNow(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, "viewer")
	owner := as(t, testutil.User1, org)
	send := func() document {
		t.Helper()
		return app.newLinks(t, owner, app.newContract(t, owner, "first", "second"), "", `{"name":"Ann"}`, `{"name":"Bob"}`)
	}

	doc := send() // without a mode they sign one after another
	early := app.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+doc.Links[1].Slug, "")
	assertAnswer(t, "too early", early, http.StatusConflict, "not_your_turn")
	if got := string(early.Data); got != `{"sender":"Acme","title":"Contract"}` {
		t.Errorf("data = %s, want the title and the sender only", got)
	}
	assertAnswer(t, "signs too early", app.sign(t, doc.Links[1].Slug, "complete"), http.StatusConflict, "not_your_turn")

	assertAnswer(t, "ann signs", app.sign(t, doc.Links[0].Slug, "complete"), http.StatusOK, "")
	if page := app.oldPage(t, doc.Links[1].Slug); page.Answers["field-first"] != "b" || page.Status != "in_progress" || page.Consent.Texts["en"] == "" {
		t.Errorf("page of bob = %+v, want the answer of ann and the consent", page)
	}
	noConsent := app.send(t, auth{}, http.MethodPost, "/v1/public/sign/"+doc.Links[1].Slug+"/complete", `{"fields":{"field-second":"b"}}`)
	assertAnswer(t, "without consent", noConsent, http.StatusUnprocessableEntity, "consent_required")

	app.exec(t, `UPDATE document SET expires_at = now() - interval '1 hour' WHERE id = $1`, doc.ID)
	voided := send()
	app.assert(t, owner, http.MethodPost, "/v1/documents/"+voided.ID+"/void", `{"reason":"mistake"}`, http.StatusOK, "")
	for code, signers := range map[string][]link{"expired": doc.Links, "voided": voided.Links} {
		for i, signer := range signers {
			assertAnswer(t, code+" "+string(rune('0'+i)), app.send(t, auth{}, http.MethodGet, "/v1/public/sign/"+signer.Slug, ""), http.StatusGone, code)
		}
	}
}

// Every action writes the address of the client into the history, and the header counts only from
// a trusted proxy. app.Test sends from 0.0.0.0.
func TestPublicSign_ForwardedFor(t *testing.T) {
	useFixturePages(t)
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
		app := accessApp{App: newApp(d), pool: d.pool}

		body := `{"template_id":"` + fixtureTemplate + `","signing_mode":"parallel","submitters":[{"name":"A"},{"name":"B"},{"name":"C"}]}`
		created := app.send(t, admin, http.MethodPost, "/v1/signing-links", body, "X-Forwarded-For", tt.header)
		var doc document
		if err := json.Unmarshal(created.Data, &doc); err != nil || created.status != http.StatusCreated {
			t.Fatalf("%q: create: %d %s, want 201", tt.header, created.status, created.body)
		}
		for i, action := range []string{"open", "complete", "decline"} {
			if got := app.sign(t, doc.Links[i].Slug, action, "X-Forwarded-For", tt.header); got.status != http.StatusOK {
				t.Errorf("%q: %s: %d %s, want 200", tt.header, action, got.status, got.body)
			}
		}

		rows := []string{}
		err := app.pool.QueryRow(t.Context(), `SELECT array_agg(type || ' ' || (body->>'ip')) FROM document_event WHERE document_id = $1`, doc.ID).Scan(&rows)
		for _, kind := range []string{"document.created", "signer.opened", "signer.signed", "signer.declined"} {
			if err != nil || !slices.Contains(rows, kind+" "+tt.want) {
				t.Errorf("%q: events = %q, %v, want %s with the address %s", tt.header, rows, err, kind, tt.want)
			}
		}
	}
}

// The refusal must not stop the others.
func TestPublicSign_OthersGoOn(t *testing.T) {
	useFixturePages(t)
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
	useFixturePages(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	for range 10 {
		signer := app.newDocument(t, admin, fixtureTemplate, 3).Links[0]
		var conflicts atomic.Int32
		won := atOnce(6, func(i int) int {
			got := app.sign(t, signer.Slug, []string{"complete", "decline"}[i%2])
			if got.status == http.StatusConflict {
				conflicts.Add(1)
			}
			return got.status
		})

		var status string
		var consistent bool
		err := app.pool.QueryRow(t.Context(), `
			SELECT s.status, count(*) = 1 AND bool_and(e.type = 'signer.' || s.status) AND bool_and((s.signed_at IS NULL) <> (s.declined_at IS NULL))
			FROM signer s JOIN document_event e ON e.signer_id = s.id AND e.type IN ('signer.signed', 'signer.declined')
			WHERE s.id = $1 GROUP BY s.status
		`, signer.ID).Scan(&status, &consistent)
		want := map[string]int32{"declined": 1, "signed": 3}[status] // the same signature again is a success
		if won != want || conflicts.Load() != 6-want || err != nil || !consistent {
			t.Fatalf("%s: winners = %d, refused = %d, one event of the final status = %t, %v", status, won, conflicts.Load(), consistent, err)
		}
	}
}
