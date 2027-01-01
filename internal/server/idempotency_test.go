package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

// post sends a request with an Idempotency-Key.
func (a accessApp) post(t *testing.T, sender auth, path, body, key string) answer {
	t.Helper()
	return a.send(t, sender, http.MethodPost, path, body, "Idempotency-Key", key)
}

// objectID is the id of the created object in an answer.
func objectID(t *testing.T, got answer) string {
	t.Helper()

	var object struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(got.Data, &object); err != nil || got.status != http.StatusCreated || object.ID == "" {
		t.Fatalf("created object: %d %s, want 201 with an id", got.status, got.body)
	}
	return object.ID
}

func (a accessApp) count(t *testing.T, table, orgID string) (n int) {
	t.Helper()

	if err := a.pool.QueryRow(t.Context(), `SELECT count(*) FROM `+table+` WHERE organization_id = $1`, orgID).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// creation is a route that takes an Idempotency-Key, with a body that it accepts.
type creation struct{ path, table, body, other string }

// creations are the routes, with what the sender needs for a document.
func (a accessApp) creations(t *testing.T, sender auth) []creation {
	t.Helper()

	template := a.newSignable(t, sender)
	document := func(title string) string {
		return `{"template_id":"` + template + `","title":"` + title + `","send":true,"signers":[` + linkSigner("first", "") + `]}`
	}
	return []creation{
		{"/v1/documents", "document", document("One"), document("Two")},
		{"/v1/templates", "template", `{"name":"One"}`, `{"name":"Two"}`},
	}
}

func TestIdempotency_Replay(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	for _, c := range app.creations(t, user) {
		key, before := uuid.NewString(), app.count(t, c.table, testutil.User1.OrganizationID)

		first := app.post(t, user, c.path, c.body, key)
		second := app.post(t, user, c.path, c.body, key)

		objectID(t, first)
		if second.status != first.status || second.body != first.body {
			t.Errorf("%s: replay %d %s, want %d %s", c.path, second.status, second.body, first.status, first.body)
		}
		if first.header.Get("Idempotency-Replayed") != "" || second.header.Get("Idempotency-Replayed") != "true" {
			t.Errorf("%s: Idempotency-Replayed %q then %q, want only the second", c.path,
				first.header.Get("Idempotency-Replayed"), second.header.Get("Idempotency-Replayed"))
		}
		if got, want := second.header.Get("Content-Type"), first.header.Get("Content-Type"); got != want {
			t.Errorf("%s: Content-Type of the replay %q, want %q", c.path, got, want)
		}
		if got := app.count(t, c.table, testutil.User1.OrganizationID); got != before+1 {
			t.Errorf("%s: %d rows of %s more, want 1", c.path, got-before, c.table)
		}
	}
}

func TestIdempotency_KeyReused(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	creations := app.creations(t, user)
	for _, c := range creations {
		key := uuid.NewString()
		objectID(t, app.post(t, user, c.path, c.body, key))

		assertAnswer(t, c.path+", another body", app.post(t, user, c.path, c.other, key), http.StatusUnprocessableEntity, "idempotency_key_reused")
	}

	// The same key and body on another route is another request.
	key := uuid.NewString()
	objectID(t, app.post(t, user, "/v1/templates", `{"name":"One"}`, key))
	assertAnswer(t, "another route", app.post(t, user, "/v1/documents", `{"name":"One"}`, key), http.StatusUnprocessableEntity, "idempotency_key_reused")
}

// running puts the key back to where it is while its first request works, or after the server has
// died: lease is how long the request may still take.
func (a accessApp) running(t *testing.T, key, lease string) {
	t.Helper()
	a.exec(t, `
		UPDATE idempotency_key SET state = 'running', status_code = NULL, response_enc = NULL, locked_until = now() + $2::interval
		WHERE key = $1
	`, key, lease)
}

func TestIdempotency_InProgress(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	key := uuid.NewString()
	objectID(t, app.post(t, user, "/v1/templates", `{"name":"One"}`, key))
	app.running(t, key, "1 minute")

	assertAnswer(t, "in progress", app.post(t, user, "/v1/templates", `{"name":"One"}`, key), http.StatusConflict, "idempotency_in_progress")
	assertAnswer(t, "another body", app.post(t, user, "/v1/templates", `{"name":"Two"}`, key), http.StatusUnprocessableEntity, "idempotency_key_reused")
}

// The server died after it had made the object and before it had stored the answer.
func TestIdempotency_AfterCrash(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	for _, c := range app.creations(t, user) {
		key, before := uuid.NewString(), app.count(t, c.table, testutil.User1.OrganizationID)
		first := objectID(t, app.post(t, user, c.path, c.body, key))
		app.running(t, key, "-1 second")

		assertAnswer(t, c.path+", another body", app.post(t, user, c.path, c.other, key), http.StatusUnprocessableEntity, "idempotency_key_reused")
		if got := objectID(t, app.post(t, user, c.path, c.body, key)); got != first {
			t.Errorf("%s: after the crash %s, want the object %s", c.path, got, first)
		}
		if got := app.count(t, c.table, testutil.User1.OrganizationID); got != before+1 {
			t.Errorf("%s: %d rows of %s more, want 1", c.path, got-before, c.table)
		}
	}
}

func TestIdempotency_OldKey(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	key, other := uuid.NewString(), uuid.NewString()
	first := objectID(t, app.post(t, user, "/v1/templates", `{"name":"One"}`, key))
	objectID(t, app.post(t, user, "/v1/templates", `{"name":"One"}`, other))
	app.exec(t, `UPDATE idempotency_key SET created_at = now() - interval '25 hours'`)

	got := app.post(t, user, "/v1/templates", `{"name":"Two"}`, key)

	if objectID(t, got) == first || got.header.Get("Idempotency-Replayed") != "" {
		t.Errorf("after 24 hours: %d %s, want a new template", got.status, got.body)
	}
	// The worker forgets the old keys that nobody asks for again.
	if err := queries.NewIdempotencyQueries(app.pool).Purge(t.Context()); err != nil {
		t.Fatalf("purge: %v", err)
	}
	var left bool
	if err := app.pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT FROM idempotency_key WHERE key = $1)`, other).Scan(&left); err != nil || left {
		t.Errorf("an old key stays in the table = %t, %v", left, err)
	}
}

func TestIdempotency_OtherOrgSameKey(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	key := uuid.NewString()
	first := objectID(t, app.post(t, as(t, testutil.User1, org), "/v1/templates", `{"name":"private"}`, key))

	for name, sender := range map[string]auth{"another user": as(t, testutil.User2, ""), "the same user at home": as(t, testutil.User1, "")} {
		got := app.post(t, sender, "/v1/templates", `{"name":"private"}`, key)
		if objectID(t, got) == first || got.header.Get("Idempotency-Replayed") != "" {
			t.Errorf("%s: %d %s, want an own template", name, got.status, got.body)
		}
	}
	if got := app.post(t, auth{}, "/v1/templates", `{"name":"private"}`, key); got.status != http.StatusUnauthorized {
		t.Errorf("no token: %d %s, want 401", got.status, got.body)
	}
}

// A refusal is the answer of the request too: nothing runs again.
func TestIdempotency_RefusalIsStored(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	key := uuid.NewString()
	body := `{"template_id":"` + uuid.NewString() + `","signers":[` + linkSigner("first", "") + `]}`

	first := app.post(t, user, "/v1/documents", body, key)
	second := app.post(t, user, "/v1/documents", body, key)

	assertAnswer(t, "first", first, http.StatusNotFound, "not_found")
	if second.body != first.body || second.header.Get("Idempotency-Replayed") != "true" {
		t.Errorf("replay %d %s, want %s", second.status, second.body, first.body)
	}
}

func TestIdempotency_AnswerIsEncrypted(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	key := uuid.NewString()
	objectID(t, app.post(t, user, "/v1/templates", `{"name":"Very private lease"}`, key))

	var stored string
	if err := app.pool.QueryRow(t.Context(), `SELECT response_enc FROM idempotency_key WHERE key = $1`, key).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, "enc:v1:") || strings.Contains(stored, "lease") {
		t.Errorf("response_enc = %q, want it encrypted", stored)
	}
}

func TestIdempotency_BadKey(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	before := app.count(t, "template", testutil.User1.OrganizationID)

	for name, key := range map[string]string{"too long": strings.Repeat("k", 256), "not ASCII": "ключ"} {
		assertAnswer(t, name, app.post(t, user, "/v1/templates", `{"name":"One"}`, key), http.StatusBadRequest, "validation_failed")
	}
	if got := app.count(t, "template", testutil.User1.OrganizationID); got != before {
		t.Errorf("%d templates more, want 0", got-before)
	}
}

// Ten requests at once make one object. Who comes while the first one works is told so.
func TestIdempotency_ParallelTen(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	for _, c := range app.creations(t, user) {
		key, before := uuid.NewString(), app.count(t, c.table, testutil.User1.OrganizationID)
		answers := make([]answer, 10)

		var wg sync.WaitGroup
		for i := range answers {
			wg.Go(func() { answers[i] = app.post(t, user, c.path, c.body, key) })
		}
		wg.Wait()

		var ids []string
		for _, got := range answers {
			if got.status == http.StatusConflict && got.Code == "idempotency_in_progress" {
				continue
			}
			ids = append(ids, objectID(t, got))
		}
		if len(slices.Compact(ids)) != 1 {
			t.Errorf("%s: ids %s, want one", c.path, fmt.Sprint(ids))
		}
		if got := app.count(t, c.table, testutil.User1.OrganizationID); got != before+1 {
			t.Errorf("%s: %d rows of %s more, want 1", c.path, got-before, c.table)
		}
	}
}
