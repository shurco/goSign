package server

import (
	"bytes"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/digitorus/pdfsign"
	"github.com/digitorus/pdfsign/revocation"
	"golang.org/x/crypto/ocsp"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/sign"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
	"github.com/shurco/firmisto/pkg/pdf/verify"
)

// checkedFile is the answer of POST /v1/verify/pdf.
type checkedFile struct {
	verify.Report
	Document *queries.VerifiedDocument `json:"document"`
}

// checkFile sends a file to be checked, without a sign-in.
func (a accessApp) checkFile(t *testing.T, file []byte) answer {
	t.Helper()
	return a.send(t, auth{}, http.MethodPost, "/v1/verify/pdf", formWith(t, "document", "secret-name.pdf", file, nil))
}

func answerData[T any](t *testing.T, got answer) (data T) {
	t.Helper()

	if err := json.Unmarshal(got.Data, &data); err != nil || got.status != http.StatusOK {
		t.Fatalf("answer: %d %s, %v, want 200", got.status, got.body, err)
	}
	return data
}

func contractPDF() []byte {
	return testpdf.Build(testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "Contract")})
}

// sealWith certifies the file as the server does.
func sealWith(t *testing.T, file []byte, cert *testutil.Cert) []byte {
	t.Helper()

	sealed, err := sign.Seal(t.Context(), file, sign.Options{Signer: cert.Key, Cert: cert.Certificate, Name: "Seal", Reason: "Complete"})
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	return sealed
}

// answered signs the file and puts into the signature what the authority says about the certificate. The
// server has no way to ask an authority on the loopback address.
func answered(t *testing.T, cert, authority *testutil.Cert, status int) []byte {
	t.Helper()

	file := contractPDF()
	doc, err := pdfsign.Open(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	doc.Sign(cert.Key, cert.Certificate).Type(pdfsign.ApprovalSignature).Format(pdfsign.DefaultFormat).
		CertificateChains([][]*x509.Certificate{{cert.Certificate, authority.Certificate}}).
		RevocationFunction(func(of, _ *x509.Certificate, brought *revocation.InfoArchival) error {
			if !of.Equal(cert.Certificate) {
				return nil
			}
			response, err := ocsp.CreateResponse(authority.Certificate, authority.Certificate, ocsp.Response{
				Status: status, SerialNumber: of.SerialNumber, RevokedAt: time.Now().Add(-time.Hour),
				ThisUpdate: time.Now().Add(-time.Minute), NextUpdate: time.Now().Add(time.Hour),
			}, authority.Key)
			if err != nil {
				return err
			}
			return brought.AddOCSP(response)
		})
	var signed bytes.Buffer
	if _, err := doc.Write(&signed); err != nil {
		t.Fatalf("sign: %v", err)
	}
	return signed.Bytes()
}

// trustedAuthority issues certificates, and the server trusts it.
func (a accessApp) trustedAuthority(t *testing.T) *testutil.Cert {
	t.Helper()

	authority := testutil.NewCert("Test authority", testutil.ECKey(elliptic.P256()), nil, func(c *x509.Certificate) {
		c.IsCA, c.KeyUsage, c.UnknownExtKeyUsage = true, x509.KeyUsageCertSign|x509.KeyUsageCRLSign, nil
	})
	trust := queries.TrustQueries{Pool: a.pool}
	if err := trust.ReplaceList(t.Context(), "test", []models.TrustCert{{Name: "Test authority", DER: authority.Certificate.Raw}}); err != nil {
		t.Fatalf("trust the authority: %v", err)
	}
	return authority
}

func TestVerifyAPI_Statuses(t *testing.T) {
	app := newAccessApp(t)
	authority := app.trustedAuthority(t)
	issue := func(name string) *testutil.Cert {
		return testutil.NewCert(name, testutil.ECKey(elliptic.P256()), authority, nil)
	}
	stranger := testutil.NewCert("Mallory", testutil.ECKey(elliptic.P256()), nil, nil)
	sealed := sealWith(t, contractPDF(), issue("Alice"))

	for status, file := range map[verify.Status][]byte{
		verify.StatusUnsigned:    contractPDF(),
		verify.StatusModified:    testpdf.Attacks(t, sealed)["page_replaced_after_certification"],
		verify.StatusRevoked:     answered(t, issue("Bob"), authority, ocsp.Revoked),
		verify.StatusUntrusted:   sealWith(t, contractPDF(), stranger),
		verify.StatusUnconfirmed: sealed,
		verify.StatusValid:       answered(t, issue("Carol"), authority, ocsp.Good),
	} {
		report := answerData[checkedFile](t, app.checkFile(t, file))
		sum := sha256.Sum256(file)
		if report.Status != status || report.SHA256 != hex.EncodeToString(sum[:]) || report.Document != nil {
			t.Errorf("%s: %+v, document %+v, want this status and no document", status, report.Report, report.Document)
		}
	}

	for name, c := range map[string]struct {
		file   []byte
		status int
		code   string
	}{
		"not a PDF": {[]byte("plain text"), http.StatusUnprocessableEntity, "pdf_damaged"},
		"too large": {append([]byte("%PDF-1.7\n"), make([]byte, 50<<20)...), http.StatusRequestEntityTooLarge, "pdf_too_large"},
	} {
		assertAnswer(t, name, app.checkFile(t, c.file), c.status, c.code)
	}
	assertAnswer(t, "no file", app.send(t, auth{}, http.MethodPost, "/v1/verify/pdf", formWith(t, "other", "a.pdf", nil, nil)),
		http.StatusBadRequest, "validation_failed")
}

// Neither a row nor a file, also none of the temporary ones of a large upload, and no name in the log.
func TestVerifyAPI_NothingStored(t *testing.T) {
	log := testutil.CaptureLog(t) // before the app, which keeps its logger
	app := newAccessApp(t)
	cert := testutil.NewCert("Alice", testutil.ECKey(elliptic.P256()), nil, nil)
	sealed := sealWith(t, contractPDF(), cert)
	temporary := t.TempDir()
	t.Setenv("TMPDIR", temporary) // a form keeps more than 16 MB in a file there

	rows := func() (count int) {
		err := app.pool.QueryRow(t.Context(), `
			SELECT (SELECT count(*) FROM file) + (SELECT count(*) FROM document) + (SELECT count(*) FROM document_event) + (SELECT count(*) FROM job)
		`).Scan(&count)
		if err != nil {
			t.Fatal(err)
		}
		return count
	}
	beforeRows, beforeFiles := rows(), storedFiles(t)

	assertAnswer(t, "sealed", app.checkFile(t, sealed), http.StatusOK, "")
	large := append([]byte("%PDF-1.7\n"), make([]byte, 20<<20)...)
	assertAnswer(t, "large", app.checkFile(t, large), http.StatusUnprocessableEntity, "pdf_damaged")

	if left, err := os.ReadDir(temporary); err != nil || len(left) != 0 {
		t.Errorf("temporary folder = %v, %v, want empty", left, err)
	}
	if got := rows(); got != beforeRows {
		t.Errorf("%d rows, want %d", got, beforeRows)
	}
	if got := storedFiles(t); got != beforeFiles {
		t.Errorf("%d stored files, want %d", got, beforeFiles)
	}
	if !strings.Contains(log.String(), "/v1/verify/pdf") {
		t.Fatal("the log has no request, so the search proves nothing")
	}
	if strings.Contains(log.String(), "secret-name") {
		t.Error("the name of the file is in the log")
	}
}

// sealedPaper is a document with its finished file.
func sealedPaper(t *testing.T) (o office, p paper, file []byte) {
	t.Helper()

	o, p, _ = signedOffice(t)
	o.runJobs(t)
	got := o.send(t, o.owner, http.MethodGet, "/v1/documents/"+p.ID+"/file", "")
	if got.status != http.StatusOK {
		t.Fatalf("finished file: %d %s", got.status, got.body)
	}
	return o, p, []byte(got.body)
}

func TestVerifyAPI_OwnDocument(t *testing.T) {
	o, p, file := sealedPaper(t)
	sum := sha256.Sum256(file)

	report := answerData[checkedFile](t, o.checkFile(t, file))
	// Our own certificate is self-signed: unchanged, but no list has its issuer.
	if report.Status != verify.StatusUntrusted || len(report.Signatures) != 1 || !report.Signatures[0].IssuedHere {
		t.Fatalf("%+v, want untrusted and issued here", report.Report)
	}
	document := report.Document
	if document == nil || document.ID != p.ID || document.Status != "completed" || document.CompletedAt == nil ||
		document.SHA256 != hex.EncodeToString(sum[:]) || document.Fingerprint != report.Signatures[0].Fingerprint {
		t.Fatalf("document = %+v, want the facts of %s", document, p.ID)
	}

	byID := answerData[queries.VerifiedDocument](t, o.send(t, auth{}, http.MethodGet, "/v1/verify/documents/"+p.ID, ""))
	if byID.ID != document.ID || byID.SHA256 != document.SHA256 || byID.Fingerprint != document.Fingerprint ||
		byID.Status != document.Status || byID.CompletedAt == nil || !byID.CompletedAt.Equal(*document.CompletedAt) {
		t.Errorf("by id = %+v, want %+v", byID, document)
	}

	// One byte more and it is not our file any more.
	if other := answerData[checkedFile](t, o.checkFile(t, append(slices.Clone(file), '\n'))); other.Document != nil {
		t.Errorf("a changed file: %+v, want no document", other.Document)
	}
}

// Who has loaded a key also has it at home. So only the hash of a file can prove that this server has sealed it.
func TestVerifyAPI_LoadedKey(t *testing.T) {
	o, p, _ := signedOffice(t)
	key := keyOf(t, o.send(t, o.owner, http.MethodPost, signingKeys+"/import", keyForm(t, standCert(), "")), http.StatusCreated)
	o.runJobs(t)
	got := o.send(t, o.owner, http.MethodGet, "/v1/documents/"+p.ID+"/file", "")

	for name, c := range map[string]struct {
		file []byte
		ours bool
	}{
		"sealed here":    {[]byte(got.body), true},
		"signed at home": {sealWith(t, contractPDF(), standCert()), false},
	} {
		report := answerData[checkedFile](t, o.checkFile(t, c.file))
		if report.Status != verify.StatusUntrusted || len(report.Signatures) != 1 || report.Signatures[0].Fingerprint != key.Fingerprint ||
			report.Signatures[0].IssuedHere != c.ours || (report.Document != nil) != c.ours {
			t.Errorf("%s: %+v, document %+v, want untrusted and issued here = %t", name, report.Report, report.Document, c.ours)
		}
	}
}

func TestVerifyAPI_PublicNoNames(t *testing.T) {
	o, p, file := sealedPaper(t)
	want := []string{"completed_at", "fingerprint", "id", "sha256", "status"}
	keys := func(data json.RawMessage) []string {
		var fields map[string]any
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		return slices.Sorted(maps.Keys(fields))
	}

	got := o.send(t, auth{}, http.MethodGet, "/v1/verify/documents/"+p.ID, "")
	if found := keys(got.Data); !slices.Equal(found, want) {
		t.Errorf("fields = %v, want %v", found, want)
	}
	for _, private := range []string{"Contract", "Signer ann", "@firmisto.local", "Acme", "Answer of", "Paris", "192.0.2.7"} {
		if strings.Contains(got.body, private) {
			t.Errorf("the answer has %q: %s", private, got.body)
		}
	}

	checked := answerData[struct {
		Document json.RawMessage `json:"document"`
	}](t, o.checkFile(t, file))
	if found := keys(checked.Document); !slices.Equal(found, want) {
		t.Errorf("fields of the document of a sent file = %v, want %v", found, want)
	}
}

func TestVerifyAPI_Draft(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	draft := o.newPaper(t, o.owner, o.template, false, linkSigner("ann", ""))
	get := func(id string) answer { return o.send(t, auth{}, http.MethodGet, "/v1/verify/documents/"+id, "") }

	for name, id := range map[string]string{"draft": draft.ID, "unknown": "00000000-0000-4000-8000-000000000000", "broken": "x"} {
		assertAnswer(t, name, get(id), http.StatusNotFound, "not_found")
	}

	sent := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", ""))
	for _, status := range []string{"sent", "declined", "expired", "voided"} {
		o.exec(t, `UPDATE document SET status = $2, finished_at = CASE WHEN $2 <> 'sent' THEN now() END WHERE id = $1`, sent.ID, status)
		got := answerData[queries.VerifiedDocument](t, get(sent.ID))
		if got.Status != status || got.CompletedAt != nil || got.SHA256 != "" || got.Fingerprint != "" {
			t.Errorf("%s: %+v, want only the status", status, got)
		}
	}
}

// Between the last signature and the run of the worker the file is being made.
func TestVerifyAPI_NotSealedYet(t *testing.T) {
	o, p, _ := signedOffice(t)

	got := answerData[queries.VerifiedDocument](t, o.send(t, auth{}, http.MethodGet, "/v1/verify/documents/"+p.ID, ""))
	if got.Status != "completed" || got.CompletedAt == nil || got.SHA256 != "" || got.Fingerprint != "" {
		t.Errorf("%+v, want completed without a file", got)
	}
}
