package server

import (
	"bytes"
	"encoding/json"
	"image/png"
	"net/http"
	"testing"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

// brandPage is the brand in the answer of GET /v1/sign/:token.
type brandPage struct {
	Brand struct {
		Name      string `json:"name"`
		Color     string `json:"color"`
		TextColor string `json:"text_color"`
		Logo      string `json:"logo"`
	} `json:"brand"`
}

func (a accessApp) signBrand(t *testing.T, token string) (page brandPage) {
	t.Helper()

	got := a.signer(t, token, http.MethodGet, "", "")
	if err := json.Unmarshal(got.Data, &page); err != nil || got.status != http.StatusOK {
		t.Fatalf("page of the signer: %d %s", got.status, got.body)
	}
	return page
}

// link is a document of the organization with one signer, and the token of the link.
func (a accessApp) link(t *testing.T, orgID string) (document, string) {
	t.Helper()

	key := a.asKey(t, orgID)
	doc := a.newLinks(t, key, a.newSignable(t, key), "", `{"name":"Ann"}`)
	return doc, doc.Links[0].Slug
}

func TestSignPage_BrandOfOwnerOrg(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	home, shared := as(t, testutil.User1, ""), as(t, testutil.User1, org)

	app.assert(t, home, http.MethodPut, brandPath, `{"branding":{"name":"Home","color":"#ffc93d"}}`, http.StatusOK, "")
	app.assert(t, home, http.MethodPut, logoPath, formWith(t, "file", "a.png", pngFile(t, 4, 4), nil), http.StatusOK, "")
	app.assert(t, shared, http.MethodPut, logoPath, formWith(t, "file", "b.png", pngFile(t, 6, 6), nil), http.StatusOK, "")
	_, mine := app.link(t, testutil.User1.OrganizationID)
	_, theirs := app.link(t, org)

	first, second := app.signBrand(t, mine).Brand, app.signBrand(t, theirs).Brand
	if first.Name != "Home" || first.Color != "#ffc93d" || first.TextColor != "#000000" || first.Logo != "/v1/sign/"+mine+"/logo" {
		t.Errorf("brand = %+v", first)
	}
	// Without a brand it is the name of the organization and the colours of Firmisto.
	if second.Name == "" || second.Name == "Home" || second.Color != "" || second.TextColor != "" || second.Logo != "/v1/sign/"+theirs+"/logo" {
		t.Errorf("brand of the other organization = %+v", second)
	}
	for token, side := range map[string]int{mine: 4, theirs: 6} {
		got := app.signer(t, token, http.MethodGet, "/logo", "")
		config, err := png.DecodeConfig(bytes.NewReader([]byte(got.body)))
		if err != nil || got.status != http.StatusOK || config.Width != side || got.header.Get("Content-Type") != "image/png" ||
			got.header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("logo: %d %q %+v, %v, want the one of %d pixels", got.status, got.header.Get("Content-Type"), config, err, side)
		}
	}

	app.assert(t, home, http.MethodDelete, logoPath, "", http.StatusOK, "")
	app.assertSigner(t, "without a logo", mine, http.MethodGet, "/logo", "", http.StatusNotFound, "not_found")
	if got := app.signBrand(t, mine).Brand; got.Logo != "" {
		t.Errorf("address of a logo that is gone: %+v", got)
	}
}

// A replaced link opens nothing, also not the logo.
func TestSignPage_LogoOfReplacedLink(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	owner := as(t, testutil.User1, "")
	app.assert(t, owner, http.MethodPut, logoPath, formWith(t, "file", "a.png", pngFile(t, 4, 4), nil), http.StatusOK, "")
	doc, old := app.link(t, testutil.User1.OrganizationID)
	app.signer(t, old, http.MethodGet, "/logo", "")

	app.exec(t, `UPDATE signer SET token_hash = sha256('another') WHERE document_id = $1`, doc.ID)
	app.assertSigner(t, "old link", old, http.MethodGet, "/logo", "", http.StatusNotFound, "not_found")
}

// The page of signatures of a completed document is made later: the logo has to be there until then.
func TestBrand_LogoKeptForSheet(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	owner := as(t, testutil.User1, "")
	upload := func(side int) {
		t.Helper()
		app.assert(t, owner, http.MethodPut, logoPath, formWith(t, "file", "a.png", pngFile(t, side, side), nil), http.StatusOK, "")
	}
	files := func() (count int) {
		t.Helper()
		if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM file WHERE kind = 'brand'`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	upload(4)
	_, token := app.link(t, testutil.User1.OrganizationID)
	if got := app.signAnswer(t, token, "first", "yes"); got.status != http.StatusOK {
		t.Fatalf("sign: %d %s", got.status, got.body)
	}

	upload(5)
	if got := files(); got != 2 {
		t.Errorf("%d files after the replacement, want the one of the completed document too", got)
	}
	upload(6) // nothing waits for the second one
	if got := files(); got != 2 {
		t.Errorf("%d files after the next one, want 2", got)
	}
}
