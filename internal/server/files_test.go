package server

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/appdir"
)

// fileStore is a store over the data of the app, with a clock that is off by the duration.
func (a accessApp) fileStore(off time.Duration) *files.Store {
	return files.New(a.pool, queries.NewSettingQueries(a.pool), appdir.LcFiles(), func() time.Time { return time.Now().Add(off) })
}

// newPicturedPage stores a page of User1 with its preview and thumbnail and returns its id.
func (a accessApp) newPicturedPage(t *testing.T) string {
	t.Helper()

	store := a.fileStore(0)
	put := func(kind, parent, mime string) string {
		f, err := store.Put(t.Context(), a.pool, files.In{
			OrgID: testutil.User1.OrganizationID, Kind: kind, ParentID: parent, MIME: mime, Data: []byte("the " + kind),
		})
		if err != nil {
			t.Fatalf("put %s: %v", kind, err)
		}
		return f.ID
	}
	page := put(files.KindPage, "", "application/pdf")
	put(files.KindPreview, page, "image/png")
	put(files.KindThumb, page, "image/png")
	return page
}

func TestFiles_ForeignOrg(t *testing.T) {
	app := newAccessApp(t)
	page := app.newPicturedPage(t)
	path := "/v1/files/" + page

	for _, variant := range []string{"preview", "thumb"} {
		got := app.send(t, as(t, testutil.User1, ""), http.MethodGet, path+"?variant="+variant, "")
		if got.status != http.StatusOK || got.body != "the "+variant || got.header.Get("Cache-Control") != "private, no-cache" {
			t.Errorf("own %s: %d %s, %q", variant, got.status, got.body, got.header.Get("Cache-Control"))
		}
		app.assert(t, as(t, testutil.User2, ""), http.MethodGet, path+"?variant="+variant, "", http.StatusNotFound, "not_found")
		app.assert(t, auth{}, http.MethodGet, path+"?variant="+variant, "", http.StatusUnauthorized, "unauthorized")
	}
	app.assert(t, as(t, testutil.User1, ""), http.MethodGet, "/v1/files/no-id?variant=preview", "", http.StatusNotFound, "not_found")
	for _, query := range []string{"", "?variant=page", "?variant=source", "?variant=other"} {
		app.assert(t, as(t, testutil.User1, ""), http.MethodGet, path+query, "", http.StatusNotFound, "not_found")
	}
}

func TestFiles_SignedURL(t *testing.T) {
	app := newAccessApp(t)
	page, other := app.newPicturedPage(t), app.newPicturedPage(t)
	signed := app.fileStore(0).URL(page, files.KindPreview)

	got := app.send(t, auth{}, http.MethodGet, signed, "")
	seconds, found := strings.CutPrefix(got.header.Get("Cache-Control"), "private, max-age=")
	age, err := strconv.Atoi(seconds)
	if got.status != http.StatusOK || got.body != "the preview" || !found || err != nil || age <= 3500 || age > 7200 {
		t.Errorf("the address: %d %s, %q, want the preview for one to two hours", got.status, got.body, got.header.Get("Cache-Control"))
	}

	address, err := url.Parse(signed)
	if err != nil {
		t.Fatal(err)
	}
	change := func(path, key, value string) string {
		query := address.Query()
		if key != "" {
			query.Set(key, value)
		}
		return path + "?" + query.Encode()
	}
	for name, path := range map[string]string{
		"another page":    change("/v1/files/"+other, "", ""),
		"another variant": change(address.Path, "variant", "thumb"),
		"changed sig":     change(address.Path, "sig", "A"+address.Query().Get("sig")),
		"empty sig":       change(address.Path, "sig", ""),
		"later end":       change(address.Path, "exp", address.Query().Get("exp")+"0"),
		"expired":         app.fileStore(-3*time.Hour).URL(page, files.KindPreview),
		"not a picture":   app.fileStore(0).URL(page, files.KindPage),
		"no id":           app.fileStore(0).URL("no-id", files.KindPreview),
	} {
		for who, sender := range map[string]auth{"nobody": {}, "the owner": as(t, testutil.User1, "")} {
			if got := app.send(t, sender, http.MethodGet, path, ""); got.status != http.StatusNotFound || got.Code != "not_found" {
				t.Errorf("%s, %s: %d %s, want 404", name, who, got.status, got.body)
			}
		}
	}
}

func TestFiles_Headers(t *testing.T) {
	app := newAccessApp(t)
	page := app.newPicturedPage(t)

	got := app.send(t, auth{}, http.MethodGet, app.fileStore(0).URL(page, files.KindThumb), "")
	for header, want := range map[string]string{
		"Content-Type": "image/png", "X-Content-Type-Options": "nosniff", "Cross-Origin-Resource-Policy": "cross-origin",
		"Content-Disposition": "",
	} {
		if value := got.header.Get(header); value != want {
			t.Errorf("%s = %q, want %q", header, value, want)
		}
	}
}

// Whoever reads the log could open the picture with the signature.
func TestFiles_LogWithoutSignature(t *testing.T) {
	log := testutil.CaptureLog(t) // before the app, which keeps its logger
	app := newAccessApp(t)
	page := app.newPicturedPage(t)
	signed := app.fileStore(0).URL(page, files.KindThumb)

	app.send(t, auth{}, http.MethodGet, signed, "")
	app.send(t, auth{}, http.MethodGet, strings.Replace(signed, "variant=thumb", "variant=preview", 1), "")

	address, err := url.Parse(signed)
	if err != nil {
		t.Fatal(err)
	}
	if got := log.String(); !strings.Contains(got, "/v1/files/"+page) || strings.Contains(got, address.Query().Get("sig")) || strings.Contains(got, "sig=") {
		t.Errorf("log = %s, want the path and no signature", got)
	}
}

// Who knows the id of a page or of a document cannot read it, also if the file is still in an old
// folder.
func TestDrive_Gone(t *testing.T) {
	app := newAccessApp(t)
	doc := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)
	for folder, name := range map[string]string{
		"pages":   fixtureAttachment + "/0.jpg",
		"signed":  "document_" + doc.ID + ".pdf",
		"uploads": doc.ID + ".png",
	} {
		file := filepath.Join(appdir.DataDir(), "lc_"+folder, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, []byte("old"), 0o600)); err != nil {
			t.Fatal(err)
		}
		// The web app answers every unknown path outside of /v1 with its page.
		if got := app.send(t, auth{}, http.MethodGet, "/drive/"+folder+"/"+name, ""); got.body == "old" || !strings.HasPrefix(got.header.Get("Content-Type"), "text/html") {
			t.Errorf("%s/%s: %d %s, want the page of the web app", folder, name, got.status, got.body)
		}
	}
}
