package sign

import (
	"bytes"
	"crypto"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/digitorus/pdfsign"
	"github.com/digitorus/pkcs7"
	"github.com/signintech/gopdf"

	"github.com/shurco/firmisto/internal/assets"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// contract is a file of one page in Letter.
func contract() []byte {
	return testpdf.Build(testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "Contract")})
}

// cyrillic is a file of one page in A4 with an embedded font.
func cyrillic(t *testing.T) []byte {
	t.Helper()

	font, err := assets.Embedded.ReadFile("fonts/LiberationSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	pdf := gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	pdf.AddPage()
	for _, err := range []error{pdf.AddTTFFontData("sans", font), pdf.SetFont("sans", "", 14), pdf.Cell(nil, "Договор № 1")} {
		if err != nil {
			t.Fatalf("make a PDF: %v", err)
		}
	}
	return pdf.GetBytesPdf()
}

// options seal for "ООО Ромашка" with a self-signed certificate, as a new organization does.
func options(key crypto.Signer) Options {
	return Options{
		Signer: key, Cert: testutil.NewCert("ООО Ромашка", key, nil, nil).Certificate,
		Name: "ООО Ромашка", Reason: "The document is complete",
	}
}

func ecOptions() Options { return options(testutil.ECKey(elliptic.P256())) }

func mustSeal(t *testing.T, data []byte, o Options) []byte {
	t.Helper()

	sealed, err := Seal(t.Context(), data, o)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	return sealed
}

// check returns what the library says about the only signature of a file. The signature is nil if the
// file has none, has more than one or cannot be read.
func check(file []byte) (signature *pdfsign.SignatureVerifyResult) {
	defer func() {
		if recover() != nil { // the parser stops this way at some damages
			signature = nil
		}
	}()
	doc, err := pdfsign.Open(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		return nil
	}
	found := doc.Verify().TrustSelfSigned(true)
	if found.Err() != nil || found.Count() != 1 {
		return nil
	}
	return &found.Signatures()[0]
}

// isValid tells whether the file has a valid signature with this very certificate.
func isValid(file []byte, cert *x509.Certificate) bool {
	signature := check(file)
	return signature != nil && signature.Valid && cert.Equal(signature.Certificate)
}

// contents returns the place of the signature in the file, in hex and with its padding, and the
// signature itself.
func contents(t *testing.T, file []byte) (start, end int, der []byte) {
	t.Helper()

	const key = "/Contents<"
	start = bytes.LastIndex(file, []byte(key)) + len(key)
	length := bytes.IndexByte(file[start:], '>')
	if start < len(key) || length < 0 {
		t.Fatal("the file has no signature")
	}
	padded, err := hex.DecodeString(string(file[start : start+length]))
	if err != nil {
		t.Fatalf("read the signature: %v", err)
	}
	// SEQUENCE with a length of two bytes: a signature has from 256 bytes to 64 KB.
	if len(padded) < 4 || padded[0] != 0x30 || padded[1] != 0x82 {
		t.Fatalf("the signature begins with % x", padded[:min(4, len(padded))])
	}
	return start, start + length, padded[:4+int(padded[2])<<8+int(padded[3])]
}

func signedData(t *testing.T, file []byte) *pkcs7.PKCS7 {
	t.Helper()

	_, _, der := contents(t, file)
	parsed, err := pkcs7.Parse(der)
	if err != nil {
		t.Fatalf("read the signature: %v", err)
	}
	return parsed
}

// pdfsig is what the tool of poppler says about a file. Without it the test is skipped, in CI it fails.
func pdfsig(t *testing.T, file []byte) string {
	t.Helper()

	tool, err := exec.LookPath("pdfsig")
	if err != nil && os.Getenv("CI") != "true" {
		t.Skip("pdfsig not found")
	}
	path := filepath.Join(t.TempDir(), "sealed.pdf")
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), tool, "-nocert", path) // who has issued the certificate is another question
	command.Env = append(os.Environ(), "LC_ALL=C")
	report, err := command.CombinedOutput() // "NSS_Init failed" in it is normal
	if err != nil {
		t.Fatalf("pdfsig: %v %s", err, report)
	}
	return string(report)
}
