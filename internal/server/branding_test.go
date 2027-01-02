package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/handlers/api"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

const (
	brandPath = "/v1/settings/branding"
	logoPath  = brandPath + "/logo"
)

// pngFile is an empty PNG picture of this size.
func pngFile(t *testing.T, width, height int) []byte {
	t.Helper()

	var out bytes.Buffer
	if err := png.Encode(&out, image.NewNRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// brandOf reads the brand of the organization of the sender.
func (a accessApp) brandOf(t *testing.T, sender auth) api.BrandingData {
	t.Helper()

	got := a.send(t, sender, http.MethodGet, brandPath, "")
	var data api.BrandingData
	if err := json.Unmarshal(got.Data, &data); err != nil || got.status != http.StatusOK {
		t.Fatalf("get brand: %d %s", got.status, got.body)
	}
	return data
}

func TestBrand_PerOrg(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleAdmin)
	member, home := as(t, testutil.User2, org), as(t, testutil.User2, "")

	app.assert(t, member, http.MethodPut, brandPath, `{"branding":{"name":"Shared"}}`, http.StatusOK, "")
	app.assert(t, home, http.MethodPut, brandPath, `{"branding":{"name":"Personal"}}`, http.StatusOK, "")
	// The body does not choose the organization.
	app.assert(t, home, http.MethodPut, brandPath, `{"organization_id":"`+org+`","branding":{"organization_id":"`+org+`","name":"stolen"}}`, http.StatusOK, "")

	for name, c := range map[string]struct {
		sender auth
		want   string
	}{
		"member": {member, "Shared"}, "owner": {as(t, testutil.User1, org), "Shared"}, "key": {app.asKey(t, org), "Shared"},
		"home": {home, "stolen"}, "stranger": {as(t, testutil.AdminUser, ""), ""},
	} {
		if got := app.brandOf(t, c.sender).Branding.Name; got != c.want {
			t.Errorf("%s: name %q, want %q", name, got, c.want)
		}
	}
}

// A foreign organization cannot be named: the routes have no id, and one who is not a member is refused.
func TestBrand_ForeignOrg(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleAdmin)
	stranger := as(t, testutil.AdminUser, org)
	app.assert(t, as(t, testutil.User2, org), http.MethodPut, brandPath, `{"branding":{"name":"Shared"}}`, http.StatusOK, "")
	app.assert(t, stranger, http.MethodGet, brandPath, "", http.StatusUnauthorized, "session_revoked")
	app.assert(t, stranger, http.MethodPut, brandPath, `{"branding":{"name":"Taken"}}`, http.StatusUnauthorized, "session_revoked")
	app.assert(t, stranger, http.MethodPut, logoPath, formWith(t, "file", "a.png", pngFile(t, 2, 2), nil), http.StatusUnauthorized, "session_revoked")
	app.assert(t, stranger, http.MethodDelete, logoPath, "", http.StatusUnauthorized, "session_revoked")
	if got := app.brandOf(t, as(t, testutil.User2, org)); got.Branding.Name != "Shared" || got.LogoFileID != "" {
		t.Errorf("brand after the refusals: %+v", got)
	}
}

func TestBrand_Values(t *testing.T) {
	app := newAccessApp(t)
	sender := as(t, testutil.User1, "")

	app.assert(t, sender, http.MethodPut, brandPath,
		`{"branding":{"name":" Acme ","color":"#AbCdEf","sender_name":"Ann","reply_to":"ann@example.com","email_footer":"One\nTwo"}}`, http.StatusOK, "")
	want := models.BrandSettings{Name: "Acme", Color: "#abcdef", SenderName: "Ann", ReplyTo: "ann@example.com", EmailFooter: "One\nTwo"}
	if got := app.brandOf(t, sender).Branding; got != want {
		t.Errorf("brand = %+v, want %+v", got, want)
	}

	for name, body := range map[string]string{
		"no brand":              `{}`,
		"color of three digits": `{"branding":{"color":"#abc"}}`,
		"color with CSS":        `{"branding":{"color":"#abcdef;}"}}`,
		"line in the name":      `{"branding":{"name":"A\r\nBcc: x@example.com"}}`,
		"line in the sender":    `{"branding":{"sender_name":"A\nB"}}`,
		"disguised name":        `{"branding":{"name":"Acme \u202etxt"}}`,
		"disguised sender":      `{"branding":{"sender_name":"\u2066Acme"}}`,
		"line in the address":   `{"branding":{"reply_to":"a@example.com\nBcc: x@example.com"}}`,
		"address with a name":   `{"branding":{"reply_to":"Ann <ann@example.com>"}}`,
		"zero byte":             `{"branding":{"email_footer":"a\u0000"}}`,
		"long name":             `{"branding":{"name":"` + strings.Repeat("a", 101) + `"}}`,
		"long footer":           `{"branding":{"email_footer":"` + strings.Repeat("a", 1001) + `"}}`,
	} {
		if got := app.send(t, sender, http.MethodPut, brandPath, body); got.status != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", name, got.status, got.body)
		}
	}
	if got := app.brandOf(t, sender).Branding; got != want {
		t.Errorf("brand after the refusals = %+v, want %+v", got, want)
	}
}

func TestBrand_Logo(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	sender := as(t, testutil.User1, "")
	upload := func(data []byte) answer {
		return app.send(t, sender, http.MethodPut, logoPath, formWith(t, "file", "logo.png", data, nil))
	}
	files := func() (count int) {
		t.Helper()
		if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM file WHERE kind = 'brand'`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}

	if got := upload(pngFile(t, 900, 600)); got.status != http.StatusOK {
		t.Fatalf("upload: %d %s", got.status, got.body)
	}
	first := app.brandOf(t, sender)
	if first.LogoFileID == "" || !strings.HasPrefix(first.Logo, "data:image/png;base64,") {
		t.Fatalf("brand with a logo: %+v", first)
	}
	if got := upload(pngFile(t, 4, 4)); got.status != http.StatusOK {
		t.Fatalf("replace: %d %s", got.status, got.body)
	}
	if second := app.brandOf(t, sender); second.LogoFileID == first.LogoFileID || files() != 1 {
		t.Errorf("after the second logo: %+v and %d files, want a new one alone", second, files())
	}

	for name, data := range map[string][]byte{
		"SVG":   []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"huge":  pngFile(t, 2001, 1),
		"large": append(pngFile(t, 1, 1), make([]byte, 1<<20)...),
	} {
		if got := upload(data); got.status != http.StatusUnprocessableEntity || got.Code != "logo_invalid" {
			t.Errorf("%s: %d %s, want 422 logo_invalid", name, got.status, got.body)
		}
	}
	app.assert(t, sender, http.MethodPut, logoPath, "", http.StatusBadRequest, "validation_failed")

	app.assert(t, sender, http.MethodDelete, logoPath, "", http.StatusOK, "")
	if got := app.brandOf(t, sender); got.LogoFileID != "" || got.Logo != "" || files() != 0 {
		t.Errorf("after the removal: %+v and %d files", got, files())
	}
	app.assert(t, sender, http.MethodDelete, logoPath, "", http.StatusOK, "")
}
