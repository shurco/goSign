package sealing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
	"github.com/shurco/firmisto/pkg/pdf/verify"
)

func TestSeal_File(t *testing.T) {
	w := newWorkshop(t)
	doc := w.contract()
	w.seal(doc.id)
	w.seal(doc.id) // the second job finds the file

	file := w.file(doc.id)
	text := testpdf.Text(t, file)
	for _, want := range []string{"The contract", "Answer of Ann", "Sale of a boat", "Ann Lee", "Buyer", "192.0.2.7", "Riga"} {
		if !strings.Contains(text, want) {
			t.Errorf("text = %s\nwant %q in it", text, want)
		}
	}
	report, err := verify.Document(t.Context(), file, verify.Options{Now: w.now(), Engine: testpdf.Engine(t)})
	if err != nil || report.Status != verify.StatusUntrusted || report.Pages != 2 || len(report.Signatures) != 1 || report.Signatures[0].Fingerprint != w.active(t) {
		t.Fatalf("report = %+v, %v, want one seal with the key of the organization over two pages", report, err)
	}

	sum := sha256.Sum256(file)
	const read = `SELECT concat_ws(' ', body->'data'->>'sha256', body->'data'->>'fingerprint', body->'data'->>'level') FROM document_event WHERE document_id = $1 AND type = 'document.sealed'`
	if got, want := w.text(read, doc.id), hex.EncodeToString(sum[:])+" "+w.active(t)+" B-B"; got != want {
		t.Errorf("event = %s, want %s", got, want)
	}
	w.wantStored(1, 2)
}

// The page of signatures fixes the journal up to the end of the document.
func TestSeal_HeadMatchesPDF(t *testing.T) {
	w := newWorkshop(t)
	doc := w.contract()
	w.seal(doc.id)

	printed := strings.Join(strings.Fields(testpdf.Text(t, w.file(doc.id))), "")
	for name, query := range map[string]string{
		"the end of the journal": `SELECT encode(hash, 'hex') FROM document_event WHERE document_id = $1 AND type = 'document.completed'`,
		"the form":               `SELECT encode(snapshot_sha256, 'hex') FROM document WHERE id = $1`,
	} {
		if hash := w.text(query, doc.id); !hasHash(printed, hash) {
			t.Errorf("the file does not have the hash %s of %s: %s", hash, name, printed)
		}
	}
}

// hasHash looks for a hash in two lines. The words of another column can stand between them.
func hasHash(text, hash string) bool {
	return strings.Contains(text, hash[:32]) && strings.Contains(text, hash[32:])
}

// Anybody can read the paper, so it must not let them in as the signer.
func TestSeal_NoToken(t *testing.T) {
	w := newWorkshop(t)
	doc := w.contract()
	w.seal(doc.id)

	file := w.file(doc.id)
	address := appURL + "/verify?document=" + doc.id
	if got := verifyURL(appURL, doc.id); got != address {
		t.Errorf("address = %s, want %s", got, address)
	}
	if !testpdf.HasQR(t, file, address) {
		t.Errorf("the file has no QR code of %s", address)
	}
	printed := strings.Join(strings.Fields(testpdf.Text(t, file)), "")
	for _, secret := range []string{doc.token, appURL + "/s/"} {
		if strings.Contains(printed, secret) || bytes.Contains(file, []byte(secret)) || testpdf.HasQR(t, file, appURL+"/s/"+doc.token) {
			t.Errorf("the file leads to the page of the signer: %s", printed)
		}
	}
}

// The process can die between the bytes and the commit.
func TestSeal_CrashAfterPut(t *testing.T) {
	w := newWorkshop(t)
	doc := w.contract()
	crash := errors.New("the worker is gone")
	_, err := w.documents.Publish(t.Context(), doc.id, signing.Sealed{}, func(ctx context.Context, q queries.Querier) (string, error) {
		if _, err := w.store.Put(ctx, q, files.In{OrgID: owner.OrgID, Kind: files.KindSigned, MIME: "application/pdf", Data: []byte("%PDF-half")}); err != nil {
			return "", err
		}
		return "", crash
	})
	if !errors.Is(err, crash) {
		t.Fatalf("error = %v, want the crash", err)
	}
	w.wantStored(0, 2)

	w.seal(doc.id)
	w.wantStored(1, 3) // the bytes of the first attempt have no row, which does no harm
	if got := w.ends(doc.id); got != "document.sealed" {
		t.Errorf("events = %q, want one seal", got)
	}
	if !bytes.HasPrefix(w.file(doc.id), []byte("%PDF-1")) {
		t.Error("the document has the file of the first attempt")
	}
}

// Every job of a lost race throws its file away.
func TestSeal_Late(t *testing.T) {
	w := newWorkshop(t)
	doc := w.contract()
	evidence, err := w.documents.Evidence(t.Context(), doc.id)
	w.ok(err)
	w.seal(doc.id)
	first := w.file(doc.id)

	w.ok(w.sealer.publish(t.Context(), evidence.Document, []byte("%PDF-late"), signing.Sealed{}))
	if !bytes.Equal(w.file(doc.id), first) {
		t.Error("the late file has replaced the first one")
	}
	w.wantStored(1, 2)
}

// The time of the job can end while the database still commits. Then the file is not thrown away.
func TestSeal_CommitStillRuns(t *testing.T) {
	for name, commits := range map[string]bool{"commits": true, "rolls back": false} {
		t.Run(name, func(t *testing.T) {
			w := newWorkshop(t)
			doc := w.contract()
			tx, err := w.pool.Begin(t.Context())
			w.ok(err)
			defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
			_, err = tx.Exec(t.Context(), `SELECT 1 FROM document WHERE id = $1 FOR UPDATE`, doc.id)
			w.ok(err)
			stored, err := w.store.Put(t.Context(), tx, files.In{OrgID: owner.OrgID, Kind: files.KindSigned, MIME: "application/pdf", Data: []byte("%PDF")})
			w.ok(err)

			result := make(chan error, 1)
			go func() { result <- w.sealer.discardUnused(t.Context(), doc.id, stored) }()
			w.waitForLock()
			if commits {
				w.ok(tx.Commit(t.Context()))
			} else {
				w.ok(tx.Rollback(t.Context()))
			}
			w.ok(<-result)
			if commits {
				w.wantStored(1, 2)
			} else {
				w.wantStored(0, 1)
			}
		})
	}
}

func TestSeal_TimeService(t *testing.T) {
	w := newWorkshop(t)
	doc := w.contract()
	w.useTSA(testutil.NewTSA(t, nil))
	w.seal(doc.id)
	if got := w.text(`SELECT body->'data'->>'level' FROM document_event WHERE document_id = $1 AND type = 'document.sealed'`, doc.id); got != "B-T" {
		t.Errorf("level = %s, want B-T", got)
	}
}
