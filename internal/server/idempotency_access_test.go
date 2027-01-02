package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

// A stored answer is only for who may still create: the right is checked before the key.
func TestIdempotency_RoleLowered(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	member, key := as(t, testutil.User2, org), uuid.NewString()
	objectID(t, app.post(t, member, "/v1/templates", `{"name":"One"}`, key))

	app.exec(t, `UPDATE organization_member SET role = 'viewer' WHERE organization_id = $1 AND user_id = $2`, org, testutil.User2.ID)
	got := app.post(t, member, "/v1/templates", `{"name":"One"}`, key)

	assertAnswer(t, "a viewer", got, http.StatusForbidden, "forbidden")
	if got.header.Get("Idempotency-Replayed") != "" {
		t.Errorf("a viewer gets a stored answer: %s", got.body)
	}
}

// The id of the client wins over the one of the key, also in a retry after a crash.
func TestIdempotency_DocumentID(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	id, key := uuid.NewString(), uuid.NewString()
	body := `{"id":"` + id + `","template_id":"` + app.newSignable(t, user) + `","signers":[` + linkSigner("first", "") + `]}`
	before := app.count(t, "document", testutil.User1.OrganizationID)

	first := objectID(t, app.post(t, user, "/v1/documents", body, key))
	app.running(t, key, "-1 second")
	again := objectID(t, app.post(t, user, "/v1/documents", body, key))

	if first != id || again != id || app.count(t, "document", testutil.User1.OrganizationID) != before+1 {
		t.Errorf("ids %s and %s, want %s and one document", first, again, id)
	}
}

// A browser on another origin may send the key and see that an answer was stored.
func TestIdempotency_CORS(t *testing.T) {
	app := newAccessApp(t)

	got := app.send(t, auth{}, http.MethodOptions, "/v1/documents", "",
		"Origin", "https://app.example.com", "Access-Control-Request-Method", http.MethodPost)

	if allowed := got.header.Get("Access-Control-Allow-Headers"); !strings.Contains(allowed, "Idempotency-Key") {
		t.Errorf("Access-Control-Allow-Headers = %q, want Idempotency-Key in it", allowed)
	}
}
