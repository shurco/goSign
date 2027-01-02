package server

import (
	"net/http"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/testutil"
)

const documentSettings = "/v1/settings/documents"

func TestDocumentSettings(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	o := newOffice(t, app, "ann")
	other := as(t, testutil.User1, app.organization(t, "viewer"))

	wantSettings := func(who auth, want string) {
		t.Helper()
		if got := o.send(t, who, http.MethodGet, documentSettings, ""); got.status != http.StatusOK || string(got.Data) != want {
			t.Errorf("settings: %d %s, want %s", got.status, got.body, want)
		}
	}
	const builtIn = `{"expire_days":30,"reminder_days":[3,7]}`
	wantSettings(o.viewer, builtIn)
	o.assert(t, o.viewer, http.MethodPut, documentSettings, builtIn, http.StatusForbidden, "forbidden")
	o.assert(t, o.key, http.MethodPut, documentSettings, builtIn, http.StatusForbidden, "forbidden")
	o.assert(t, o.owner, http.MethodPut, documentSettings, `{"expire_days":5}`, http.StatusBadRequest, "validation_failed")
	o.assert(t, o.owner, http.MethodPut, documentSettings, `{"expire_days":500,"reminder_days":[]}`, http.StatusUnprocessableEntity, "fields_invalid")

	o.assert(t, o.owner, http.MethodPut, documentSettings, `{"expire_days":0,"reminder_days":[5,1,5]}`, http.StatusOK, "")
	wantSettings(o.owner, `{"expire_days":0,"reminder_days":[1,5]}`)
	wantSettings(other, builtIn) // of another organization

	p := o.newPaper(t, o.owner, o.template, false, linkSigner("ann", "ann@example.com"))
	if p.ExpiresAt != nil {
		t.Errorf("expires_at = %s, want none", *p.ExpiresAt)
	}
}

func TestDocuments_UpdateSent(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	o := newOffice(t, app, "ann")
	o.useMail(t)
	p := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", ""))
	path := "/v1/documents/" + p.ID
	if p.ExpiresAt == nil {
		t.Fatal("a new document has no deadline, want the default of 30 days")
	}

	later := time.Now().Add(60 * 24 * time.Hour).UTC().Format(time.RFC3339)
	got := paperFrom(t, o.send(t, o.owner, http.MethodPatch, path, `{"expires_at":"`+later+`","reminder_days":[2]}`), http.StatusOK)
	if got.Status != "sent" || got.ExpiresAt == nil || !sameInstant(*got.ExpiresAt, later) { // the offset is that of the server
		t.Errorf("extended = %+v, want %s", got, later)
	}

	o.assert(t, o.owner, http.MethodPatch, path, `{"expires_at":"2000-01-01T00:00:00Z"}`, http.StatusUnprocessableEntity, "fields_invalid")
	o.assert(t, o.owner, http.MethodPatch, path, `{"reminder_days":[2],"title":"New"}`, http.StatusConflict, "already_sent")
	o.assert(t, o.viewer, http.MethodPatch, path, `{"expires_at":null}`, http.StatusForbidden, "forbidden")
	stranger := as(t, testutil.User1, app.organization(t, "viewer"))
	o.assert(t, stranger, http.MethodPatch, path, `{"expires_at":null}`, http.StatusNotFound, "not_found")

	o.assert(t, o.owner, http.MethodPost, path+"/void", `{"reason":"wrong file"}`, http.StatusOK, "")
	o.assert(t, o.owner, http.MethodPatch, path, `{"expires_at":null}`, http.StatusGone, "voided")
}

func sameInstant(a, b string) bool {
	first, err := time.Parse(time.RFC3339, a)
	second, errSecond := time.Parse(time.RFC3339, b)
	return err == nil && errSecond == nil && first.Equal(second)
}
