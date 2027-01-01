package tasks

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shurco/firmisto/pkg/geolocation"
	"github.com/shurco/firmisto/pkg/netguard"
)

const goodDatabase = "the database before" // only its bytes are compared

// geoLiteCall downloads from a handler into a folder that already has a database.
type geoLiteCall struct {
	client geoLite2Client
	server *httptest.Server
	dbPath string
}

func newGeoLiteCall(t *testing.T, handler http.HandlerFunc) geoLiteCall {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	call := geoLiteCall{
		client: newGeoLite2Client(netguard.Public.Allow(netip.MustParsePrefix("127.0.0.1/32"))),
		server: server,
		dbPath: filepath.Join(t.TempDir(), "GeoLite2-City.mmdb"),
	}
	if err := os.WriteFile(call.dbPath, []byte(goodDatabase), 0o600); err != nil {
		t.Fatal(err)
	}
	return call
}

func (c geoLiteCall) fetch(t *testing.T, path string) error {
	t.Helper()
	return c.client.fetch(t.Context(), c.server.URL+path, c.dbPath)
}

// assertRefused checks that the download failed, the old database is untouched and nothing else is left.
func (c geoLiteCall) assertRefused(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error = %v, want one with %q", err, want)
	}
	if got, readErr := os.ReadFile(c.dbPath); readErr != nil || string(got) != goodDatabase {
		t.Errorf("the database before = %d bytes, %v, want it unchanged", len(got), readErr)
	}
	files, readErr := os.ReadDir(filepath.Dir(c.dbPath))
	if readErr != nil || len(files) != 1 {
		t.Errorf("files = %v, %v, want only the database", files, readErr)
	}
}

func answer(body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }
}

func TestGeoLite_Formats(t *testing.T) {
	database := cityDatabase("GeoLite2-City")
	for name, body := range map[string][]byte{
		"file":   database,
		"gzip":   gzipped(t, database),
		"tar.gz": gzipped(t, tarOf(t, "GeoLite2-City_20261225/LICENSE.txt", []byte("text"), "../../GeoLite2-City.mmdb", database)),
	} {
		t.Run(name, func(t *testing.T) {
			call := newGeoLiteCall(t, answer(body))
			if err := call.fetch(t, "/db"); err != nil {
				t.Fatalf("fetch: %v", err)
			}
			service, err := geolocation.NewService(call.dbPath)
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			t.Cleanup(func() { _ = service.Close() })
			if got := service.GetLocationString("8.8.8.8"); got != "Riga" {
				t.Errorf("location = %q, want Riga", got)
			}
			if files, err := os.ReadDir(filepath.Dir(call.dbPath)); err != nil || len(files) != 1 {
				t.Errorf("files = %v, %v, want only the database", files, err)
			}
		})
	}
}

func TestGeoLite_TooLarge(t *testing.T) {
	for name, announced := range map[string]bool{"with a length": true, "without a length": false} {
		t.Run(name, func(t *testing.T) {
			call := newGeoLiteCall(t, func(w http.ResponseWriter, _ *http.Request) {
				if announced {
					w.Header().Set("Content-Length", "2048")
				} else {
					w.(http.Flusher).Flush()
				}
				_, _ = w.Write(make([]byte, 2048))
			})
			call.client.maxDownload = 1024
			call.assertRefused(t, call.fetch(t, "/db.mmdb"), "too large")
		})
	}
}

func TestGeoLite_ArchiveBomb(t *testing.T) {
	const limit = 1 << 20
	zeros := make([]byte, limit+1)
	for name, body := range map[string][]byte{
		"gzip":                gzipped(t, zeros),
		"database in the tar": gzipped(t, tarOf(t, "GeoLite2-City.mmdb", zeros)),
		"another file in it":  gzipped(t, tarOf(t, "README.txt", zeros, "GeoLite2-City.mmdb", cityDatabase("GeoLite2-City"))),
	} {
		t.Run(name, func(t *testing.T) {
			call := newGeoLiteCall(t, answer(body))
			call.client.maxUnpacked = limit
			call.assertRefused(t, call.fetch(t, "/db.tar.gz"), "too large")
		})
	}
}

func TestGeoLite_BadFileKeepsOld(t *testing.T) {
	database := cityDatabase("GeoLite2-City")
	archive := gzipped(t, tarOf(t, "GeoLite2-City.mmdb", database))
	for name, tt := range map[string]struct {
		handler http.HandlerFunc
		want    string
	}{
		"empty answer":      {answer(nil), "not a usable"},
		"web page":          {answer([]byte("<html>sign in</html>")), "not a usable"},
		"another database":  {answer(cityDatabase("GeoLite2-ASN")), "not a usable"},
		"no database in it": {answer(gzipped(t, tarOf(t, "README.txt", []byte("text")))), "no .mmdb file"},
		"half an archive":   {answer(archive[:len(archive)/2]), "unexpected EOF"},
		"broken checksum":   {answer(append(bytes.Clone(archive[:len(archive)-8]), make([]byte, 8)...)), "checksum"},
		"broken connection": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100000")
			_, _ = w.Write(database)
		}, "unexpected EOF"},
		"error of the server": {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }, "status 401"},
	} {
		t.Run(name, func(t *testing.T) {
			call := newGeoLiteCall(t, tt.handler)
			call.assertRefused(t, call.fetch(t, "/db"), tt.want)
		})
	}
}

// MaxMind redirects to its storage, so redirects work, but only to public addresses and not for ever.
func TestGeoLite_RedirectToPrivate(t *testing.T) {
	call := newGeoLiteCall(t, func(w http.ResponseWriter, r *http.Request) {
		if target := r.URL.Query().Get("to"); target != "" {
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		left := strings.TrimPrefix(r.URL.Path, "/hops/")
		if left == "" {
			_, _ = w.Write(cityDatabase("GeoLite2-City"))
			return
		}
		http.Redirect(w, r, "/hops/"+left[1:], http.StatusFound)
	})

	for _, target := range []string{"http://10.0.0.1/db", "http://169.254.169.254/latest/meta-data/", "http://[::1]/db", "file:///etc/passwd"} {
		call.assertRefused(t, call.fetch(t, "/?to="+target), netguard.ErrForbidden.Error())
	}
	call.assertRefused(t, call.fetch(t, "/hops/xxxxxx"), "status 302")
	if err := call.fetch(t, "/hops/xxxxx"); err != nil {
		t.Errorf("five redirects: %v", err)
	}
}

// Both callers log the error, and it goes to the settings page too.
func TestGeoLite_KeyNotLogged(t *testing.T) {
	const key = "hidden-key"
	var referers []string
	call := newGeoLiteCall(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/echo":
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "no such page: "+r.URL.String())
		case "/redirect":
			http.Redirect(w, r, "/storage", http.StatusFound)
		case "/bad-redirect":
			w.Header().Set("Location", "http://127.0.0.1:bad/?"+r.URL.RawQuery)
			w.WriteHeader(http.StatusFound)
		default:
			referers = append(referers, r.Referer())
			w.WriteHeader(http.StatusForbidden)
		}
	})

	for _, address := range []string{
		call.server.URL + "/echo", call.server.URL + "/redirect", call.server.URL + "/bad-redirect",
		"http://127.0.0.1:1/db", "http://127.0.0.1:bad/db", "http://10.0.0.1/db",
	} {
		err := call.client.fetch(t.Context(), address+"?license_key="+key, call.dbPath)
		if err == nil || strings.Contains(err.Error(), key) {
			t.Errorf("%s: %v, want an error without the key", address, err)
		}
	}
	if len(referers) != 1 || referers[0] != "" {
		t.Errorf("Referer at the target of the redirect = %q, want one empty", referers)
	}
}

func gzipped(t *testing.T, content []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	if _, err := w.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// tarOf takes a name and its content in turn.
func tarOf(t *testing.T, files ...any) []byte {
	t.Helper()
	var out bytes.Buffer
	w := tar.NewWriter(&out)
	for i := 0; i < len(files); i += 2 {
		content := files[i+1].([]byte)
		if err := w.WriteHeader(&tar.Header{Name: files[i].(string), Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// cityDatabase is a MaxMind DB file in which every IPv4 address is in Riga.
// Format: https://maxmind.github.io/MaxMind-DB/
func cityDatabase(databaseType string) []byte {
	const (
		text, uint16Type, uint32Type, mapType = 2 << 5, 5 << 5, 6 << 5, 7 << 5 // the type and, added to it, the size
		array, uint64Type                     = 11 - 7, 9 - 7                  // a second byte after a first one with the size
		separator                             = 16                             // zero bytes between the tree and the data
	)
	str := func(s string) string { return string([]byte{byte(text + len(s))}) + s }
	number := func(kind byte, n uint16) string {
		return string(binary.BigEndian.AppendUint16([]byte{kind + 2}, n))
	}
	object := func(pairs ...string) string {
		return string([]byte{byte(mapType + len(pairs)/2)}) + strings.Join(pairs, "")
	}

	const nodes = 1
	record := []byte{0, 0, nodes + separator} // the first byte of the data
	tree := append(bytes.Clone(record), record...)
	data := object(str("city"), object(str("names"), object(str("en"), str("Riga"))))
	metadata := object(
		str("binary_format_major_version"), number(uint16Type, 2),
		str("binary_format_minor_version"), number(uint16Type, 0),
		str("build_epoch"), string([]byte{1, uint64Type, 1}),
		str("database_type"), str(databaseType),
		str("description"), object(str("en"), str("test")),
		str("ip_version"), number(uint16Type, 4),
		str("languages"), string([]byte{1, array})+str("en"),
		str("node_count"), number(uint32Type, nodes),
		str("record_size"), number(uint16Type, 24),
	)
	return bytes.Join([][]byte{tree, make([]byte, separator), []byte(data), []byte("\xab\xcd\xefMaxMind.com"), []byte(metadata)}, nil)
}

// A worker that was killed during a download leaves up to 500 MB, and the next one has the same PID.
func TestGeoLite_RemovesStagedFiles(t *testing.T) {
	call := newGeoLiteCall(t, answer([]byte("not a database")))
	for _, suffix := range []string{".tmp-1", ".tmp-ABC"} {
		if err := os.WriteFile(call.dbPath+suffix, []byte("half"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	call.assertRefused(t, call.fetch(t, "/"), "not a usable")
}
