package signing

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const (
	pngBytes = "\x89PNG\r\n\x1a\nthe picture"
	pdfBytes = "%PDF-1.7\nthe scan"
)

// filing is a desk with a store, and a sent document where "ann" and then "bob" have a file field each.
type filing struct {
	*desk
	store *files.Store
	dir   string // of the bytes
	doc   *Document
}

func fileForm(page string, w, h float64, roles ...string) *docform.Form {
	form := &docform.Form{Title: "Own form", Pages: []docform.Page{{ID: "p1", FileID: page}}}
	for i, role := range roles {
		form.Roles = append(form.Roles, docform.Role{ID: role, Name: role})
		form.Fields = append(form.Fields, docform.Field{
			ID: "file-" + role, Type: docform.TypeFile, RoleID: role, Required: true,
			Places: []docform.Place{{PageID: "p1", Y: 0.3 * float64(i), W: w, H: h}},
		})
	}
	return form
}

func newFiling(t *testing.T) filing {
	t.Helper()

	d := newDesk(t, "ann", "bob")
	dir := t.TempDir()
	store := files.New(d.pool, queries.NewSettingQueries(d.pool), dir, time.Now)
	d.service.opts.Files = store
	in := d.input("ann", "bob")
	in.TemplateID, in.Form = "", fileForm(d.page, 0.9, 0.2, "ann", "bob")
	return filing{d, store, dir, d.send(d.create(in).ID)}
}

func (f filing) attach(role, fieldID, name, data string) (files.File, error) {
	return f.service.Attach(f.t.Context(), f.token(f.doc, role), fieldID, name, []byte(data))
}

func (f filing) attached(role string) files.File {
	f.t.Helper()

	stored, err := f.attach(role, "file-"+role, role+".pdf", pdfBytes+role)
	if err != nil {
		f.t.Fatalf("attach for %s: %v", role, err)
	}
	return stored
}

func (f filing) complete(role string, value any) error {
	return f.service.Complete(f.t.Context(), f.token(f.doc, role), CompleteInput{
		Values: map[string]any{"file-" + role: value}, Consent: agreed,
	}, Meta{})
}

// A signer reaches only their own file fields.
func TestSignFile_ForeignSigner(t *testing.T) {
	f := newFiling(t)

	for _, field := range []string{"file-bob", "no-such-field"} {
		_, err := f.attach("ann", field, "scan.pdf", pdfBytes)
		wantRefusal(t, err, 404, webutil.CodeNotFound)
	}
	_, err := f.attach("bob", "file-bob", "scan.pdf", pdfBytes)
	wantRefusal(t, err, 409, webutil.CodeNotYourTurn)
	if got := f.text(`SELECT count(*)::text FROM file WHERE kind = 'attachment'`); got != "0" {
		t.Errorf("%s files were stored, want none", got)
	}
}

func TestSignFile_FakeType(t *testing.T) {
	f := newFiling(t)

	_, err := f.attach("ann", "file-ann", "scan.pdf", "<!DOCTYPE html><script>alert(1)</script>")
	if fields := wantRefusal(t, err, 422, webutil.CodeFieldsInvalid); fields["file-ann"] == "" {
		t.Errorf("fields = %q, want a text for the field", fields)
	}
	stored, err := f.attach("ann", "file-ann", "../photo\n.pdf", pngBytes)
	ok(t, err)
	if stored.MIME != "image/png" || stored.Name != "../photo.pdf.png" || stored.FieldID != "file-ann" {
		t.Errorf("file = %+v, want the type of the content and a name without control characters", stored)
	}
}

func TestSignFile_ReplacedIsDeleted(t *testing.T) {
	f := newFiling(t)
	first := f.attached("ann")
	second := f.attached("ann")

	if _, err := os.Stat(filepath.Join(f.dir, first.Key)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the bytes of the first file: %v, want none", err)
	}
	if data, _, err := f.store.Open(t.Context(), user1.OrgID, second.ID); err != nil || string(data) != pdfBytes+"ann" {
		t.Errorf("the second file = %q, %v", data, err)
	}
	if got := f.text(`SELECT string_agg(id::text, ' ') FROM file WHERE kind = 'attachment'`); got != second.ID {
		t.Errorf("files = %s, want only %s", got, second.ID)
	}
}

// The sender opens a downloaded file by its extension, so the signer does not choose it.
func TestCleanFileName_Extension(t *testing.T) {
	pdf, jpeg := attachmentTypes["application/pdf"], attachmentTypes["image/jpeg"]
	long := strings.Repeat("a", maxFileName)
	for _, c := range []struct {
		name       string
		extensions []string
		want       string
	}{
		{"scan.hta", pdf, "scan.hta.pdf"},
		{"scan.bat.", pdf, "scan.bat..pdf"},
		{"Scan.PDF", pdf, "Scan.PDF"},
		{"photo.jpeg", jpeg, "photo.jpeg"},
		{"photo.pdf", jpeg, "photo.pdf.jpg"},
		{" \n", pdf, "file.pdf"},
		{long, pdf, long[4:] + ".pdf"},
	} {
		if got := cleanFileName(c.name, c.extensions); got != c.want {
			t.Errorf("cleanFileName(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

// A form that asks one signer for more files than a signer may attach could never be signed.
func TestSend_TooManyFiles(t *testing.T) {
	d := newDesk(t, "ann")
	in := d.input("ann")
	form := fileForm(d.page, 0.9, 0.2, "ann")
	for _, id := range []string{"2", "3", "4", "5", "6"} {
		field := form.Fields[0]
		field.ID, field.Required = id, false
		form.Fields = append(form.Fields, field)
	}
	in.TemplateID, in.Form = "", form
	doc := d.create(in)

	fields := wantRefusal(t, d.service.Send(t.Context(), user1, doc.ID, Meta{}), 422, webutil.CodeFieldsInvalid)
	if fields["6"] == "" {
		t.Errorf("fields = %q, want a text for the sixth field", fields)
	}

	form.Fields = form.Fields[:maxAttachments]
	d.send(d.create(in).ID)
}

func TestComplete_FileOfOtherSigner(t *testing.T) {
	f := newFiling(t)
	ann := f.attached("ann")
	ok(t, f.complete("ann", map[string]any{"file_id": ann.ID}))

	fields := wantRefusal(t, f.complete("bob", map[string]any{"file_id": ann.ID}), 422, webutil.CodeFieldsInvalid)
	if fields["file-bob"] == "" {
		t.Errorf("fields = %q, want a text for the field", fields)
	}
}

// The signer only says which file it is.
func TestComplete_File(t *testing.T) {
	f := newFiling(t)
	stored := f.attached("ann")
	answer := map[string]any{"file_id": stored.ID, "name": "another.pdf", "sha256": strings.Repeat("0", 64)}

	ok(t, f.complete("ann", answer))
	ok(t, f.complete("ann", answer)) // the answer of the server was lost

	want := `{"file-ann":{"file_id":"` + stored.ID + `","name":"ann.pdf","sha256":"` + hexSum(pdfBytes+"ann") + `"}}`
	if got := f.text(`SELECT "values"::text FROM signer WHERE document_id = $1 AND role_id = 'ann'`, f.doc.ID); got != want {
		t.Errorf("answers = %s, want %s", got, want)
	}
	f.wantIntact(f.doc.ID)

	receipt, err := f.service.Receipt(t.Context(), f.token(f.doc, "ann"))
	ok(t, err)
	if !receipt.SignedAt.Equal(f.now) || receipt.NextSigner != "Signer bob" || receipt.Completed || len(receipt.SignatureIDs) != 0 {
		t.Errorf("receipt = %+v", receipt)
	}

	signed, err := f.service.SignedWith(t.Context(), f.load(f.doc.ID))
	ok(t, err)
	own := signed[f.load(f.doc.ID).Signers[0].ID].Files
	if len(signed) != 1 || len(own) != 1 || own[0].FileID != stored.ID || own[0].Name != "ann.pdf" {
		t.Errorf("signed = %+v", signed)
	}

	bob := f.attached("bob")
	ok(t, f.complete("bob", map[string]any{"file_id": bob.ID}))
	receipt, err = f.service.Receipt(t.Context(), f.token(f.doc, "bob"))
	ok(t, err)
	if !receipt.Completed || receipt.NextSigner != "" {
		t.Errorf("receipt = %+v, want a completed document", receipt)
	}

	evidence, err := f.service.Evidence(t.Context(), f.doc.ID)
	ok(t, err)
	if got := evidence.Page.Signers[0].Files; len(got) != 1 || got[0].Name != "ann.pdf" || got[0].SHA256 != hexSum(pdfBytes+"ann") {
		t.Errorf("files on the page of signatures = %+v", got)
	}
}

// The files belong to who had the link, like the answers.
func TestUpdateSigner_DeletesFiles(t *testing.T) {
	f := newFiling(t)
	f.attached("ann")

	ok(t, f.service.UpdateSigner(t.Context(), user1, f.doc.Signers[0].ID, "Eve", "eve@example.com", "", Meta{}))

	if got := f.text(`SELECT count(*)::text FROM file WHERE kind = 'attachment'`); got != "0" {
		t.Errorf("%s files are left, want none", got)
	}
}

// The name and the hash of a file are printed, so the author has to give them room.
func TestSend_FilePlaceTooSmall(t *testing.T) {
	d := newDesk(t, "ann")
	in := d.input("ann")
	in.TemplateID, in.Form = "", fileForm(d.page, 0.1, 0.02, "ann")
	doc := d.create(in)

	fields := wantRefusal(t, d.service.Send(t.Context(), user1, doc.ID, Meta{}), 422, webutil.CodeFieldsInvalid)
	if fields["file-ann"] == "" {
		t.Errorf("fields = %q, want a text for the field", fields)
	}
}

// Nothing more is uploaded by one who has signed, and by nobody after the deadline.
func TestSignFile_Late(t *testing.T) {
	f := newFiling(t)
	stored := f.attached("ann")
	ok(t, f.complete("ann", map[string]any{"file_id": stored.ID}))
	_, err := f.attach("ann", "file-ann", "scan.pdf", pdfBytes)
	wantRefusal(t, err, 409, webutil.CodeAlreadySigned)

	in := f.input("ann", "bob")
	deadline := f.now.Add(time.Hour)
	in.TemplateID, in.Form, in.ExpiresAt = "", fileForm(f.page, 0.9, 0.2, "ann", "bob"), &deadline
	f.doc = f.send(f.create(in).ID)
	f.now = deadline
	_, err = f.attach("ann", "file-ann", "scan.pdf", pdfBytes)
	wantRefusal(t, err, 410, webutil.CodeExpired)
}

// The way of the first signature of the role that says it.
func TestMethodOf(t *testing.T) {
	form := docform.Form{Fields: []docform.Field{{ID: "other", RoleID: "bob"}, {ID: "first", RoleID: "ann"}, {ID: "second", RoleID: "ann"}}}
	values := map[string]any{
		"other" + docform.MethodSuffix: docform.MethodUpload, "second" + docform.MethodSuffix: docform.MethodTyped,
	}
	if got := methodOf(form, "ann", values); got != docform.MethodTyped {
		t.Errorf("methodOf = %q, want %q", got, docform.MethodTyped)
	}
}
