package trust

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/digitorus/pkcs7"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/netguard"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// identity is an entry of a list, as Adobe writes them.
func identity(action, root int, certificate []byte) string {
	return fmt.Sprintf(`<Identity><ImportAction>%d</ImportAction><Certificate>%s</Certificate><Trust><Root>%d</Root></Trust></Identity>`,
		action, base64.StdEncoding.EncodeToString(certificate), root)
}

// list is a file like those of Adobe: a PDF with the entries in an attached file.
func list(name string, identities ...string) []byte {
	text := `<?xml version="1.0" encoding="UTF-8"?><SecuritySettings><TrustedIdentities>` + strings.Join(identities, "\n") + `</TrustedIdentities></SecuritySettings>`
	return testpdf.File{
		Pages:   []testpdf.Page{{W: 612, H: 792}},
		Catalog: "/Names << /EmbeddedFiles << /Names [(" + name + ") << /Type /Filespec /EF << /F 4 0 R >> >>] >> >>",
		Objects: []string{testpdf.Stream("/Type /EmbeddedFile", text)},
	}.Build()
}

// brainpool is a certificate with a key of RFC 5639, which OpenSSL has made: crypto/x509 makes none.
func brainpool(t *testing.T) []byte {
	t.Helper()

	der, err := os.ReadFile("../../pkg/pdf/verify/testdata/brainpoolP256r1.ca.der")
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func TestParse(t *testing.T) {
	ca := func(name string) []byte { return testutil.NewCA(name, nil).Raw }
	certs, err := parse(list(settingsFile,
		identity(1, 1, ca("Added")), identity(2, 1, ca("Changed")), identity(3, 1, ca("Withdrawn")),
		identity(1, 0, ca("Not for signatures")), identity(1, 1, []byte("not a certificate")), identity(1, 1, brainpool(t)),
	))
	var names []string
	for _, cert := range certs {
		names = append(names, cert.Name)
	}
	if err != nil || !slices.Equal(names, []string{"Added", "Changed", "Authority of OpenSSL"}) {
		t.Errorf("names = %v, %v", names, err)
	}

	for name, file := range map[string][]byte{
		"empty":           nil,
		"no PDF":          []byte("<html>Sorry</html>"),
		"no attachment":   testpdf.Build(testpdf.Page{W: 612, H: 792}),
		"other file":      list("Other.xml", identity(1, 1, ca("Added"))),
		"no certificates": list(settingsFile),
		"only withdrawn":  list(settingsFile, identity(3, 1, ca("Withdrawn"))),
		"no XML":          testpdf.File{Pages: []testpdf.Page{{W: 1, H: 1}}, Catalog: "/Names << /EmbeddedFiles << /Names [(SecuritySettings.xml) << /EF << /F 4 0 R >> >>] >> >>", Objects: []string{testpdf.Stream("", "text")}}.Build(),
	} {
		if certs, err := parse(file); err == nil || certs != nil {
			t.Errorf("%s: %d certificates, %v, want an error", name, len(certs), err)
		}
	}
}

func TestDownload_Cancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		cancel() // the download has begun
		<-r.Context().Done()
	}))
	defer server.Close()
	if file, err := download(ctx, server.Client(), server.URL); file != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("%d bytes, %v, want none and context.Canceled", len(file), err)
	}
}

func TestDownload_Refused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/large" {
			_, _ = w.Write(make([]byte, maxList+1))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	for _, path := range []string{"/large", "/missing"} {
		if file, err := download(t.Context(), server.Client(), server.URL+path); file != nil || err == nil {
			t.Errorf("%s: %d bytes, %v, want an error", path, len(file), err)
		}
	}
	if _, err := download(t.Context(), netguard.Client(netguard.Public, downloadTimeout), server.URL); !errors.Is(err, netguard.ErrForbidden) {
		t.Errorf("local address: %v, want ErrForbidden", err)
	}
}

func TestTrust_BrainpoolRoot(t *testing.T) {
	q := &queries.TrustQueries{Pool: testutil.NewTestDB(t)}
	if err := q.ReplaceList(t.Context(), "a", []models.TrustCert{{Name: "Brainpool", DER: brainpool(t)}}); err != nil {
		t.Fatal(err)
	}
	roots, err := q.Roots(t.Context())
	if err != nil {
		t.Fatalf("roots: %v", err)
	}
	cert, err := pkcs7.ParseCertificate(brainpool(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cert.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}}); err != nil {
		t.Errorf("the authority is not a root: %v", err)
	}
}

// stored are the lists in the table with the names of their certificates.
func stored(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()

	rows, err := pool.Query(t.Context(), `SELECT list || ': ' || name FROM trust_list ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestTrust_FailedDownloadKeepsList(t *testing.T) {
	pool := testutil.NewTestDB(t)
	q := &queries.TrustQueries{Pool: pool}
	if _, err := pool.Exec(t.Context(), `DELETE FROM trust_list`); err != nil {
		t.Fatal(err)
	}
	answers := map[string][]byte{
		"/a": list(settingsFile, identity(1, 1, testutil.NewCA("Old A", nil).Raw)),
		"/b": list(settingsFile, identity(1, 1, testutil.NewCA("Old B", nil).Raw)),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(answers[r.URL.Path]) }))
	defer server.Close()
	run := func() error {
		return update(t.Context(), q, server.Client(), map[string]string{"a": server.URL + "/a", "b": server.URL + "/b"})
	}
	assert := func(step string, want ...string) {
		t.Helper()
		if got := stored(t, pool); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", step, got, want)
		}
	}

	if err := run(); err != nil {
		t.Fatalf("first download: %v", err)
	}
	assert("first download", "a: Old A", "b: Old B")

	answers["/a"] = list(settingsFile, identity(1, 1, testutil.NewCA("New A", nil).Raw))
	if err := run(); err != nil {
		t.Fatalf("on the same day: %v", err)
	}
	assert("on the same day", "a: Old A", "b: Old B")

	if _, err := pool.Exec(t.Context(), `UPDATE trust_list SET created_at = created_at - interval '2 days'`); err != nil {
		t.Fatal(err)
	}
	for name, broken := range map[string][]byte{"no answer": nil, "damaged": []byte("%PDF-1.7"), "empty list": list(settingsFile)} {
		answers["/b"] = broken
		if err := run(); err == nil {
			t.Errorf("%s: no error", name)
		}
		assert(name, "a: Old A", "b: Old B")
	}

	answers["/b"] = list(settingsFile, identity(1, 1, testutil.NewCA("New B", nil).Raw), identity(1, 1, testutil.NewCA("More B", nil).Raw))
	if err := run(); err != nil {
		t.Fatalf("the next day: %v", err)
	}
	assert("the next day", "a: New A", "b: More B", "b: New B")
}
