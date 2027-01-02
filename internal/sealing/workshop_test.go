package sealing

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

const (
	appURL = "https://app.example.com"
	// pixel is a drawn signature.
	pixel = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
)

// workshop is where User1 lets people sign and where the files are made.
type workshop struct {
	*testKeys
	t         *testing.T
	dir       string // of the stored files
	store     *files.Store
	documents *signing.Service
	settings  *queries.SettingQueries
	sealer    *Sealer
}

func newWorkshop(t *testing.T) *workshop {
	t.Helper()

	w := &workshop{testKeys: newTestKeys(t), t: t, dir: t.TempDir()}
	previous := queries.DB
	queries.New(w.pool) // the settings of the emails are read there
	t.Cleanup(func() { queries.DB = previous })
	w.settings = queries.NewSettingQueries(w.pool)
	w.store = files.New(w.pool, w.settings, w.dir, time.Now)
	w.documents = signing.New(w.pool, signing.Options{AppURL: appURL})
	w.sealer = New(w.pool, w.store, testpdf.Engine(t), w.Keys, w.documents, w.settings, appURL)
	return w
}

// contract is a completed document with one signer, and the token of the link.
type contract struct{ id, page, token string }

func (w *workshop) contract() contract {
	w.t.Helper()

	page, err := w.store.Put(w.t.Context(), w.pool, files.In{
		OrgID: owner.OrgID, Kind: files.KindPage, MIME: "application/pdf", Width: 612, Height: 792,
		Data: testpdf.Build(testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "The contract "+uuid.NewV4().String())}),
	})
	w.ok(err)
	form := &docform.Form{
		Roles: []docform.Role{{ID: "ann", Name: "Buyer"}},
		Pages: []docform.Page{{ID: "p1", FileID: page.ID}},
		Fields: []docform.Field{
			{ID: "name", Type: docform.TypeText, RoleID: "ann", Places: []docform.Place{{PageID: "p1", X: 0.1, Y: 0.3, W: 0.4, H: 0.05}}},
			{ID: "sign", Type: docform.TypeSignature, RoleID: "ann", Places: []docform.Place{{PageID: "p1", X: 0.1, Y: 0.4, W: 0.2, H: 0.1}}},
		},
	}
	doc, err := w.documents.Create(w.t.Context(), owner, signing.CreateInput{
		Form: form, Title: "Sale of a boat", Send: true,
		Signers: []signing.SignerInput{{RoleID: "ann", Name: "Ann Lee", Email: "ann@example.com", Delivery: "link"}},
	}, signing.Meta{})
	w.ok(err)
	link, err := w.documents.Link(w.t.Context(), owner, doc.Signers[0].ID, signing.Meta{})
	w.ok(err)
	token := strings.TrimPrefix(link, appURL+"/s/")
	view, err := w.documents.View(w.t.Context(), token)
	w.ok(err)
	w.ok(w.documents.Complete(w.t.Context(), token, signing.CompleteInput{
		Values: map[string]any{"name": "Answer of Ann", "sign": pixel}, Consent: signing.Consent{Version: view.Consent.Version, Locale: "en"},
	}, signing.Meta{IP: "192.0.2.7", Location: "Riga"}))
	return contract{doc.ID, page.ID, token}
}

func (w *workshop) ok(err error) {
	w.t.Helper()

	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *workshop) exec(query string, args ...any) {
	w.t.Helper()

	_, err := w.pool.Exec(w.t.Context(), query, args...)
	w.ok(err)
}

func (w *workshop) text(query string, args ...any) (value string) {
	w.t.Helper()

	w.ok(w.pool.QueryRow(w.t.Context(), query, args...).Scan(&value))
	return value
}

// file returns the finished file of the document.
func (w *workshop) file(docID string) []byte {
	w.t.Helper()

	doc, err := w.documents.Document(w.t.Context(), owner.OrgID, docID)
	w.ok(err)
	data, _, err := w.store.Open(w.t.Context(), owner.OrgID, doc.FileID)
	w.ok(err)
	return data
}

// wantStored checks how many finished files the database has, and all files that are on the disk.
func (w *workshop) wantStored(finished, all int) {
	w.t.Helper()

	var rows, found int
	w.ok(w.pool.QueryRow(w.t.Context(), `SELECT count(*) FROM file WHERE kind = 'signed'`).Scan(&rows))
	w.ok(filepath.WalkDir(w.dir, func(_ string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			found++
		}
		return err
	}))
	if rows != finished || found != all {
		w.t.Errorf("%d finished files and %d on the disk, want %d and %d", rows, found, finished, all)
	}
}

// ends is what the journal says about the file: the events after document.completed, with the reason.
func (w *workshop) ends(docID string) string {
	w.t.Helper()

	return w.text(`
		SELECT coalesce(string_agg(concat_ws(' ', type, body->'data'->>'reason'), ', ' ORDER BY seq), '')
		FROM document_event WHERE document_id = $1 AND type LIKE 'document.seal%'
	`, docID)
}

// swapPage gives a page another content, and also its row if the change is a careful one.
func (w *workshop) swapPage(page string, careful bool) {
	w.t.Helper()

	other := testpdf.Build(testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "Another contract")})
	path := filepath.Join(w.dir, filepath.FromSlash(w.text(`SELECT storage_key FROM file WHERE id = $1`, page)))
	w.ok(os.WriteFile(path, other, 0o600))
	if careful {
		sum := sha256.Sum256(other)
		w.exec(`UPDATE file SET sha256 = $2, size = $3 WHERE id = $1`, page, sum[:], len(other))
	}
}

// waitForLock returns when a statement waits for the lock of another transaction.
func (w *workshop) waitForLock() {
	w.t.Helper()

	const waiting = `SELECT count(*)::text FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`
	for deadline := time.Now().Add(cleanUpTimeout); w.text(waiting) == "0"; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			w.t.Fatal("nobody waits for the lock")
		}
	}
}

// useTSA saves the address of a time service.
func (w *workshop) useTSA(address string) {
	w.t.Helper()

	_, err := w.settings.PatchGlobalSetting(w.t.Context(), TSASetting, map[string]any{"url": address}, TSASetting)
	w.ok(err)
}

// loadKey gives User1 a certificate of their own.
func (w *workshop) loadKey() *KeyInfo {
	w.t.Helper()

	return w.imported(w.t, modern, testutil.NewCert("Acme", testutil.RSAKey(), nil, nil))
}

func (w *workshop) seal(docID string) {
	w.t.Helper()

	if err := w.sealer.Seal(context.WithoutCancel(w.t.Context()), docID); err != nil {
		w.t.Fatalf("seal: %v", err)
	}
}
