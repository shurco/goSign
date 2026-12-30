package verify

import (
	"bytes"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/digitorus/pdf"
	"github.com/digitorus/pdfsign"
	"golang.org/x/crypto/ocsp"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/pdf/sign"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
)

// authority issues certificates and answers over HTTP which of them are revoked.
type authority struct {
	*testutil.Cert
	url      string
	requests atomic.Int64
	revoked  map[string]time.Time // by serial number
	silent   bool                 // answers nothing useful
}

func newAuthority(t *testing.T) *authority {
	t.Helper()

	a := &authority{revoked: map[string]time.Time{}}
	a.Cert = testutil.NewCert("Test authority", testutil.ECKey(elliptic.P256()), nil, func(c *x509.Certificate) {
		c.IsCA, c.KeyUsage, c.UnknownExtKeyUsage = true, x509.KeyUsageCertSign|x509.KeyUsageCRLSign, nil
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.requests.Add(1)
		answer, err := a.answer(r)
		if err != nil {
			t.Errorf("authority: %v", err)
		}
		if a.silent {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write(answer)
	}))
	t.Cleanup(server.Close)
	a.url = server.URL
	return a
}

func (a *authority) answer(r *http.Request) ([]byte, error) {
	now := time.Now()
	if strings.HasSuffix(r.URL.Path, "/crl") {
		list := x509.RevocationList{Number: big.NewInt(1), ThisUpdate: now.Add(-time.Hour), NextUpdate: now.Add(time.Hour)}
		for serial, at := range a.revoked {
			number, _ := new(big.Int).SetString(serial, 10)
			list.RevokedCertificateEntries = append(list.RevokedCertificateEntries, x509.RevocationListEntry{SerialNumber: number, RevocationTime: at})
		}
		return x509.CreateRevocationList(rand.Reader, &list, a.Certificate, a.Key)
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	request, err := ocsp.ParseRequest(body)
	if err != nil {
		return nil, err
	}
	response := ocsp.Response{Status: ocsp.Good, SerialNumber: request.SerialNumber, ThisUpdate: now.Add(-time.Hour), NextUpdate: now.Add(time.Hour)}
	if at, ok := a.revoked[request.SerialNumber.String()]; ok {
		response.Status, response.RevokedAt = ocsp.Revoked, at
	}
	return ocsp.CreateResponse(a.Certificate, a.Certificate, response, a.Key)
}

// issue makes a certificate with both addresses of the authority.
func (a *authority) issue(name string, edit func(*x509.Certificate)) *testutil.Cert {
	return testutil.NewCert(name, testutil.ECKey(elliptic.P256()), a.Cert, func(c *x509.Certificate) {
		c.OCSPServer, c.CRLDistributionPoints = []string{a.url + "/ocsp"}, []string{a.url + "/crl"}
		if edit != nil {
			edit(c)
		}
	})
}

func (a *authority) revoke(cert *testutil.Cert, at time.Time) {
	a.revoked[cert.SerialNumber.String()] = at
}

// options trust the authority and ask it.
func (a *authority) options(t *testing.T) Options {
	roots := x509.NewCertPool()
	roots.AddCert(a.Certificate)
	return Options{Roots: roots, HTTP: http.DefaultClient, Now: time.Now(), Engine: testpdf.Engine(t)}
}

func contract() []byte {
	return testpdf.Build(
		testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "Contract")},
		testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "Page two")},
	)
}

// seal certifies a file like the server does.
func seal(t *testing.T, file []byte, cert *testutil.Cert) []byte {
	t.Helper()

	sealed, err := sign.Seal(t.Context(), file, sign.Options{Signer: cert.Key, Cert: cert.Certificate, Name: "Seal", Reason: "Complete"})
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	return sealed
}

// approve adds a signature that allows others after it. edit changes it.
func approve(t *testing.T, file []byte, cert *testutil.Cert, edit func(*pdfsign.SignBuilder)) []byte {
	t.Helper()

	return write(t, file, func(doc *pdfsign.Document) {
		builder := doc.Sign(cert.Key, cert.Certificate).Type(pdfsign.ApprovalSignature).Format(pdfsign.PAdES_B)
		if edit != nil {
			edit(builder)
		}
	})
}

// stamp adds a time stamp of the document.
func stamp(t *testing.T, file []byte, cert *testutil.Cert) []byte {
	t.Helper()

	url := testutil.NewTSAWith(t, cert, nil)
	return write(t, file, func(doc *pdfsign.Document) { doc.Timestamp(url) })
}

func write(t *testing.T, file []byte, add func(*pdfsign.Document)) []byte {
	t.Helper()

	doc, err := pdfsign.Open(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	add(doc)
	var signed bytes.Buffer
	if _, err := doc.Write(&signed); err != nil {
		t.Fatalf("sign: %v", err)
	}
	return signed.Bytes()
}

func mustCheck(t *testing.T, file []byte, o Options) *Report {
	t.Helper()

	report, err := Document(t.Context(), file, o)
	if err != nil {
		t.Fatalf("Document: %v", err)
	}
	return report
}

func rootOf(t *testing.T, file []byte) pdf.Value {
	t.Helper()

	reader, err := pdf.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return reader.Trailer().Key("Root")
}

func pageOf(t *testing.T, file []byte) pdf.Value {
	t.Helper()
	return rootOf(t, file).Key("Pages").Key("Kids").Index(0)
}

// with updates a dictionary of the file: it gets more entries.
func with(t *testing.T, file []byte, dictionary pdf.Value, entries string) []byte {
	t.Helper()

	text := strings.TrimSuffix(testpdf.Dictionary(dictionary), ">>") + entries + " >>"
	return testpdf.Update(t, file, map[uint32]string{dictionary.GetPtr().GetID(): text}, "")
}

// withVisibleField adds a field that covers the first page. Its value is an object of the file, or with
// 0 the one that the next signature will be.
func withVisibleField(t *testing.T, file []byte, value uint32) []byte {
	t.Helper()

	root, page := rootOf(t, file), pageOf(t, file)
	reader, err := pdf.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	field := uint32(reader.Trailer().Key("Size").Int64())
	if value == 0 {
		value = field + 3 // pdfsign leaves one number out
	}
	old := root.Key("AcroForm").Key("Fields").Index(0).GetPtr().GetID()
	return testpdf.Update(t, file, map[uint32]string{
		field:     fmt.Sprintf("<< /Type /Annot /Subtype /Widget /FT /Sig /T (Cover) /F 4 /Rect [0 0 612 792] /AP << /N %d 0 R >> /V %d 0 R >>", field+1, value),
		field + 1: testpdf.Stream("/Type /XObject /Subtype /Form /BBox [0 0 612 792]", "1 0 0 rg 0 0 612 792 re f"),
		root.GetPtr().GetID(): strings.TrimSuffix(testpdf.Dictionary(root, "AcroForm"), ">>") +
			fmt.Sprintf("/AcroForm << /SigFlags 3 /Fields [%d 0 R %d 0 R] >> >>", old, field),
		page.GetPtr().GetID(): strings.TrimSuffix(testpdf.Dictionary(page), ">>") + fmt.Sprintf("/Annots [%d 0 R] >>", field),
	}, "")
}
