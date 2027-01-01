package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

const scan = "%PDF-1.7\nthe scan"

// fileOffice is an office whose contract asks every role for a file in the place of the text.
func fileOffice(t *testing.T, roles ...string) office {
	t.Helper()

	useDataDir(t)
	o := newOffice(t, newAccessApp(t), roles...)
	o.exec(t, `UPDATE template SET content = replace(content::text, '"text"', '"file"')::jsonb WHERE id = $1`, o.template)
	return o
}

// attach sends a file as the page of the signer does.
func (a accessApp) attach(t *testing.T, token, fieldID, data string, headers ...string) answer {
	t.Helper()

	body := formWith(t, "file", "scan.pdf", []byte(data), map[string]string{"field_id": fieldID})
	return a.signer(t, token, http.MethodPost, "/files", body, headers...)
}

func TestSignView_WaitingHidesForm(t *testing.T) {
	o := fileOffice(t, "ann", "bob")
	p := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", ""), linkSigner("bob", ""))

	var waiting map[string]json.RawMessage
	got := o.signer(t, o.token(t, o.owner, p, 1), http.MethodGet, "", "")
	if err := json.Unmarshal(got.Data, &waiting); err != nil {
		t.Fatalf("page: %d %s", got.status, got.body)
	}
	for _, key := range []string{"message", "expires_at", "timezone", "signers", "form", "answers", "draft", "pages", "consent"} {
		if _, found := waiting[key]; found {
			t.Errorf("before the turn the page has %s: %s", key, got.body)
		}
	}
	if string(waiting["sender"]) == "" || string(waiting["title"]) != `"Contract"` {
		t.Errorf("before the turn = %s, want the title and the sender", got.body)
	}

	var page struct {
		Sender   struct{ Name, Organization string }
		Timezone string
		Signers  []struct {
			Name, State string
			Me          bool
		}
		Pages []struct {
			ID            string
			Preview       string `json:"preview_url"`
			Width, Height float64
		}
		Consent struct {
			Version, Locale, Text string
			Texts                 map[string]string
		}
	}
	got = o.signer(t, o.token(t, o.owner, p, 0), http.MethodGet, "", "")
	if err := json.Unmarshal(got.Data, &page); err != nil {
		t.Fatalf("page: %d %s", got.status, got.body)
	}
	if page.Sender.Organization != "Acme" || page.Sender.Name != testutil.User1.Name || page.Timezone == "" {
		t.Errorf("sender = %+v in %q", page.Sender, page.Timezone)
	}
	if len(page.Signers) != 2 || !page.Signers[0].Me || page.Signers[1].Me || page.Signers[1].Name != "Signer bob" || page.Signers[1].State != "waiting" {
		t.Errorf("signers = %+v", page.Signers)
	}
	if len(page.Pages) != 1 || page.Pages[0].ID == "" || page.Pages[0].Width == 0 || !strings.Contains(page.Pages[0].Preview, "variant=preview") {
		t.Errorf("pages = %+v", page.Pages)
	}
	if page.Consent.Locale != "en" || page.Consent.Text == "" || page.Consent.Text != page.Consent.Texts["en"] {
		t.Errorf("consent = %+v", page.Consent)
	}
}

func TestSignFile_UploadAndDownload(t *testing.T) {
	o := fileOffice(t, "ann")
	p := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", ""))
	token := o.token(t, o.owner, p, 0)

	assertAnswer(t, "unknown link", o.attach(t, "x", "field-ann", scan), http.StatusNotFound, "not_found")
	// Refused before the routes, so without the headers of the signer pages.
	packed := o.send(t, auth{}, http.MethodPost, "/v1/sign/"+token+"/files", scan, "Content-Encoding", "gzip")
	assertAnswer(t, "compressed", packed, http.StatusUnsupportedMediaType, "validation_failed")
	assertAnswer(t, "too large", o.attach(t, token, "field-ann", scan+strings.Repeat("a", 10<<20)), http.StatusRequestEntityTooLarge, "validation_failed")

	got := o.attach(t, token, "field-ann", scan)
	var file struct {
		FileID string `json:"file_id"`
		Name   string `json:"name"`
		Size   int    `json:"size"`
		SHA256 string `json:"sha256"`
	}
	if err := json.Unmarshal(got.Data, &file); err != nil || got.status != http.StatusOK || file.Name != "scan.pdf" || file.Size != len(scan) || len(file.SHA256) != 64 {
		t.Fatalf("attach: %d %s", got.status, got.body)
	}
	path := "/v1/files/" + file.FileID
	o.assert(t, o.owner, http.MethodGet, path, "", http.StatusNotFound, "not_found") // a draft of the signer

	view := o.signPage(t, token)
	signed := o.signer(t, token, http.MethodPost, "/complete",
		`{"values":{"field-ann":{"file_id":"`+file.FileID+`"}},"consent":{"version":"`+view.Consent.Version+`","locale":"en"}}`)
	var receipt struct {
		SignedAt     string   `json:"signed_at"`
		SignatureIDs []string `json:"signature_ids"`
		NextSigner   string   `json:"next_signer"`
		Completed    bool     `json:"completed"`
	}
	if err := json.Unmarshal(signed.Data, &receipt); err != nil || signed.status != http.StatusOK || receipt.SignedAt == "" || receipt.SignatureIDs == nil || !receipt.Completed {
		t.Fatalf("complete: %d %s", signed.status, signed.body)
	}

	for _, member := range []auth{o.owner, o.viewer, o.key} {
		download := o.send(t, member, http.MethodGet, path, "")
		if download.status != http.StatusOK || download.body != scan || !strings.HasPrefix(download.header.Get("Content-Disposition"), "attachment;") {
			t.Errorf("download: %d %q", download.status, download.header.Get("Content-Disposition"))
		}
	}
	o.assert(t, as(t, testutil.User2, ""), http.MethodGet, path, "", http.StatusNotFound, "not_found") // another organization

	got = o.send(t, o.owner, http.MethodGet, "/v1/documents/"+p.ID, "")
	var doc struct {
		Timezone string `json:"timezone"`
		Signers  []struct {
			IP    string `json:"ip"`
			Files []struct {
				FileID string `json:"file_id"`
			} `json:"files"`
		} `json:"signers"`
	}
	if err := json.Unmarshal(got.Data, &doc); err != nil || doc.Timezone == "" || doc.Signers[0].IP == "" ||
		len(doc.Signers[0].Files) != 1 || doc.Signers[0].Files[0].FileID != file.FileID {
		t.Errorf("document: %s", got.body)
	}
}
