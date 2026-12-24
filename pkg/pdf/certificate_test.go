package pdf

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/assets"
)

func TestGenerateSignatureCertificatePDF(t *testing.T) {
	assetPaths, err := assets.EnsureOnDisk(t.TempDir())
	if err != nil {
		t.Fatalf("failed to prepare assets: %v", err)
	}
	cert, err := GenerateSignatureCertificatePDF(SignatureCertificateInput{
		DocumentName: "Test Document",
		Reference:    "submission_123",
		AssetsDir:    assetPaths.Dir,
		QRURL:        "https://example.com/public/sign/slug/certificate",
		Signers: []SignatureCertificateSigner{
			{Name: "Alice", Email: "alice@example.com"},
			{Name: "Bob", Email: "bob@example.com"},
		},
	})
	if err != nil {
		t.Fatalf("GenerateSignatureCertificatePDF() error: %v", err)
	}
	if len(cert) == 0 {
		t.Fatalf("expected non-empty PDF bytes")
	}
	if got := pageCountFromBytes(t, cert); got < 1 {
		t.Fatalf("expected at least 1 page, got %d", got)
	}
}

func TestAppendSignatureCertificate(t *testing.T) {
	assetPaths, err := assets.EnsureOnDisk(t.TempDir())
	if err != nil {
		t.Fatalf("failed to prepare assets: %v", err)
	}
	base := buildTestPDF(t, 1, "base")
	cert, err := GenerateSignatureCertificatePDF(SignatureCertificateInput{
		DocumentName: "Test Document",
		Reference:    "submission_123",
		AssetsDir:    assetPaths.Dir,
		QRURL:        "https://example.com/public/sign/slug/certificate",
		Signers: []SignatureCertificateSigner{
			{Name: "Alice", Email: "alice@example.com"},
		},
	})
	if err != nil {
		t.Fatalf("GenerateSignatureCertificatePDF() error: %v", err)
	}

	merged, err := AppendSignatureCertificate(base, cert)
	if err != nil {
		t.Fatalf("AppendSignatureCertificate() error: %v", err)
	}
	if len(merged) <= len(base) {
		t.Fatalf("expected merged PDF to be larger than base PDF")
	}
	gotPages := pageCountFromBytes(t, merged)
	if gotPages < 2 {
		t.Fatalf("expected merged PDF to have at least 2 pages, got %d", gotPages)
	}
}

func TestCertificate_NoVerificationClaim(t *testing.T) {
	text := certificateText(t, SignatureCertificateSigner{Name: "Alice Жанна", Email: "alice@example.com"})

	for _, want := range []string{"Alice Жанна", "alice@example.com"} {
		if !strings.Contains(text, want) {
			t.Errorf("certificate text lacks %q:\n%s", want, text)
		}
	}
	for _, claim := range []string{"Email verified", "Recipient Verification"} {
		if strings.Contains(text, claim) {
			t.Errorf("certificate claims %q, nothing verifies it", claim)
		}
	}
}

// A long name must stay left of the signature box (x = 370) instead of running under it.
func TestCertificate_LongTextStaysClearOfSignature(t *testing.T) {
	bbox := certificateText(t, SignatureCertificateSigner{
		Name:  "Константин Константинопольский-Преображенский Александрович Longlastwordxyz",
		Email: "konstantin.konstantinopolsky-preobrazhensky.alexandrovich@very-long-domain.example.com",
	}, "-bbox")

	words := regexp.MustCompile(`xMax="([0-9.]+)"[^>]*>(Longlastwordxyz|konstantin\.[^<]*)<`).FindAllStringSubmatch(bbox, -1)
	if len(words) != 2 {
		t.Fatalf("expected the end of the name and the email in pdftotext output, got %d matches:\n%s", len(words), bbox)
	}
	for _, m := range words {
		xMax, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			t.Fatalf("parse xMax %q: %v", m[1], err)
		}
		if xMax > 370 {
			t.Errorf("%q ends at x=%.1f, under the signature box", m[2], xMax)
		}
	}
}

// Shrinking a long email must not shrink the rows printed after it.
func TestCertificate_LongEmailKeepsFontSize(t *testing.T) {
	sentBox := regexp.MustCompile(`<word [^>]*>Sent:</word>`)
	short := certificateText(t, SignatureCertificateSigner{Name: "Alice", Email: "a@example.com"}, "-bbox")
	long := certificateText(t, SignatureCertificateSigner{Name: "Alice", Email: strings.Repeat("a", 90) + "@example.com"}, "-bbox")

	if want, got := sentBox.FindString(short), sentBox.FindString(long); want == "" || got != want {
		t.Errorf("Sent row changed after a long email: %q, want %q", got, want)
	}
}

// certificateText renders a one-signer certificate and returns its pdftotext output.
func certificateText(t *testing.T, signer SignatureCertificateSigner, args ...string) string {
	t.Helper()
	pdftotext, err := exec.LookPath("pdftotext")
	if err != nil {
		if os.Getenv("CI") == "true" {
			t.Fatal("pdftotext is required in CI (install poppler-utils)")
		}
		t.Skip("pdftotext not found")
	}
	assetPaths, err := assets.EnsureOnDisk(t.TempDir())
	if err != nil {
		t.Fatalf("failed to prepare assets: %v", err)
	}
	cert, err := GenerateSignatureCertificatePDF(SignatureCertificateInput{
		Reference: "submission_123",
		AssetsDir: assetPaths.Dir,
		QRURL:     "https://example.com/public/sign/slug/certificate",
		Signers:   []SignatureCertificateSigner{signer},
	})
	if err != nil {
		t.Fatalf("GenerateSignatureCertificatePDF() error: %v", err)
	}
	path := filepath.Join(t.TempDir(), "cert.pdf")
	if err := os.WriteFile(path, cert, 0o600); err != nil {
		t.Fatalf("write certificate: %v", err)
	}
	out, err := exec.CommandContext(t.Context(), pdftotext, append(args, path, "-")...).Output()
	if err != nil {
		t.Fatalf("pdftotext: %v", err)
	}
	return string(out)
}
