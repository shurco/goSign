package server

import (
	"net/http"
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

// A finished signer may look at the document again. That is an event, but it changes no status.
func TestPublicSign_OpenKeepsStatus(t *testing.T) {
	app := newAccessApp(t)
	doc := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)

	for i, last := range []struct{ action, status string }{{"complete", "completed"}, {"decline", "declined"}} {
		signer := doc.Links[i]
		app.sign(t, signer.Slug, last.action)
		app.sign(t, signer.Slug, "open")
		var status string
		if err := app.pool.QueryRow(t.Context(), `SELECT status FROM submitter WHERE id = $1`, signer.ID).Scan(&status); err != nil || status != last.status {
			t.Errorf("open after %s: status = %q, %v, want %q", last.action, status, err, last.status)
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
