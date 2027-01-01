package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/testutil"
)

const (
	storageSettings = "/v1/server/settings/storage"
	storageTest     = storageSettings + "/test"
)

// bucket is an S3 server with one bucket. It refuses every access key but "good-key".
type bucket struct {
	*httptest.Server
	mu     sync.Mutex
	files  map[string][]byte
	names  []string          // of all files that were ever written
	refuse map[string]string // method to the code of S3
	calls  int
}

func newBucket(t *testing.T) *bucket {
	t.Helper()

	b := &bucket{files: map[string][]byte{}, refuse: map[string]string{}}
	b.Server = httptest.NewServer(b)
	t.Cleanup(b.Close)
	return b
}

func (b *bucket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.calls++

	code := b.refuse[r.Method]
	if !strings.Contains(r.Header.Get("Authorization"), "Credential=good-key/") {
		code = "InvalidAccessKeyId"
	}
	if code != "" {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `<Error><Code>`+code+`</Code><Message>words of the server</Message></Error>`)
		return
	}
	w.Header().Set("ETag", `"tag"`)
	switch r.Method {
	case http.MethodPut:
		if strings.HasPrefix(r.Header.Get("X-Amz-Content-Sha256"), "STREAMING-") {
			body = joinChunks(body)
		}
		b.files[r.URL.Path], b.names = body, append(b.names, r.URL.Path)
	case http.MethodDelete:
		delete(b.files, r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.ServeContent(w, r, "", time.Now(), bytes.NewReader(b.files[r.URL.Path]))
	}
}

// joinChunks reads a body of the signature version 4: "size;chunk-signature=...", the bytes, and so on.
func joinChunks(body []byte) []byte {
	var joined []byte
	for {
		head, rest, _ := bytes.Cut(body, []byte("\r\n"))
		size, _, _ := strings.Cut(string(head), ";")
		length, err := strconv.ParseInt(size, 16, 32)
		if err != nil || length == 0 || int(length)+2 > len(rest) {
			return joined
		}
		joined, body = append(joined, rest[:length]...), rest[length+2:]
	}
}

type storageForm struct {
	Provider string `json:"provider"`
	Bucket   string `json:"bucket"`
	Region   string `json:"region"`
	Endpoint string `json:"endpoint"`
	KeyID    string `json:"access_key_id"`
	Secret   string `json:"secret_access_key"`
}

func (b *bucket) form() storageForm {
	return storageForm{Provider: "s3", Bucket: "acme", Region: "eu-west-1", Endpoint: b.URL, KeyID: "good-key", Secret: "hidden-storage"}
}

func (a accessApp) sendStorage(t *testing.T, method, path string, form storageForm) answer {
	t.Helper()

	body, err := json.Marshal(form)
	if err != nil {
		t.Fatalf("encode the form: %v", err)
	}
	got := a.send(t, as(t, testutil.AdminUser, ""), method, path, string(body))
	if strings.Contains(got.body, "hidden") || strings.Contains(got.body, "words of the server") {
		t.Errorf("%s: %s, want neither the secret nor the words of the server", path, got.body)
	}
	return got
}

// assertStorageFailed expects a 502 with the reason.
func assertStorageFailed(t *testing.T, step string, got answer, want string) {
	t.Helper()

	var data struct{ Error string }
	_ = json.Unmarshal(got.Data, &data)
	if got.status != http.StatusBadGateway || got.Code != "storage_failed" || data.Error != want {
		t.Errorf("%s: %d %s, want 502 storage_failed with %q", step, got.status, got.body, want)
	}
}

func TestStorageCheck_WritesReadsDeletes(t *testing.T) {
	app, b := newAccessApp(t), newBucket(t)
	before := app.settingsData(t)
	for range 2 {
		if got := app.sendStorage(t, http.MethodPost, storageTest, b.form()); got.status != http.StatusOK || !strings.Contains(got.body, `"warning":""`) {
			t.Fatalf("check: %d %s", got.status, got.body)
		}
	}
	if len(b.files) != 0 || len(b.names) != 2 || b.names[0] == b.names[1] || !strings.HasPrefix(b.names[0], "/acme/") {
		t.Errorf("files = %v of %v, want two names and nothing left", b.files, b.names)
	}
	if app.settingsData(t) != before {
		t.Error("the check saved the settings")
	}
}

func TestStorageCheck_WrongKey(t *testing.T) {
	app, b := newAccessApp(t), newBucket(t)
	form := b.form()
	form.KeyID = "bad-key"
	assertStorageFailed(t, "wrong key", app.sendStorage(t, http.MethodPost, storageTest, form), "write: InvalidAccessKeyId")
}

func TestStorageCheck_ReadOnlyBucket(t *testing.T) {
	app, b := newAccessApp(t), newBucket(t)
	b.refuse[http.MethodPut] = "AccessDenied"
	assertStorageFailed(t, "no right to write", app.sendStorage(t, http.MethodPost, storageTest, b.form()), "write: AccessDenied")

	b.refuse = map[string]string{http.MethodGet: "AccessDenied"}
	assertStorageFailed(t, "no right to read", app.sendStorage(t, http.MethodPost, storageTest, b.form()), "read: AccessDenied")
	if len(b.files) != 0 {
		t.Error("the file stayed after the failed check")
	}

	// Documents can be kept without the right to delete them.
	b.refuse = map[string]string{http.MethodDelete: "AccessDenied"}
	if got := app.sendStorage(t, http.MethodPost, storageTest, b.form()); got.status != http.StatusOK || !strings.Contains(got.body, `"warning":"delete: AccessDenied"`) {
		t.Errorf("no right to delete: %d %s, want 200 with a warning", got.status, got.body)
	}
}

func TestStorageCheck_NoConnection(t *testing.T) {
	app, b := newAccessApp(t), newBucket(t)
	form := b.form()
	b.Close()
	assertStorageFailed(t, "closed port", app.sendStorage(t, http.MethodPost, storageTest, form), "write: the connection failed")
	form.Endpoint = "http://169.254.169.254" // the metadata of a cloud
	assertStorageFailed(t, "metadata", app.sendStorage(t, http.MethodPost, storageTest, form), "write: forbidden address")
}

// sameStorage and otherStorage are changes of the form without a secret, against the saved settings.
var sameStorage = map[string]func(*storageForm){
	"same":             func(*storageForm) {},
	"slash at the end": func(f *storageForm) { f.Endpoint += "/" },
	"empty access key": func(f *storageForm) { f.KeyID = "" }, // the page does not know it
	"new secret":       func(f *storageForm) { f.KeyID, f.Secret = "", "hidden-new" },
}

func otherStorage(address string) map[string]func(*storageForm) {
	return map[string]func(*storageForm){
		"other address":    func(f *storageForm) { f.Endpoint = address },
		"AWS":              func(f *storageForm) { f.Endpoint = "" },
		"other access key": func(f *storageForm) { f.KeyID = "other-key" },
	}
}

// With another address or access key the saved secret would go where nobody has entered it.
func TestStorageCheck_SavedSecretSameEndpoint(t *testing.T) {
	app, b, other := newAccessApp(t), newBucket(t), newBucket(t)
	form := b.form()
	form.Secret = ""
	app.assertStorage(t, "nothing is saved", http.MethodPost, storageTest, form, "storage_secret_required")
	app.assertStorage(t, "save", http.MethodPut, storageSettings, b.form(), "")

	before := app.settingsData(t)
	for name, change := range sameStorage {
		changed := form
		change(&changed)
		app.assertStorage(t, name, http.MethodPost, storageTest, changed, "")
	}
	calls := b.calls
	for name, change := range otherStorage(other.URL) {
		changed := form
		change(&changed)
		app.assertStorage(t, name, http.MethodPost, storageTest, changed, "storage_secret_required")
	}
	if b.calls != calls || other.calls != 0 {
		t.Error("a refused check called a storage")
	}
	form.Endpoint, form.KeyID, form.Secret = other.URL, "", "hidden-new" // saving takes the saved access key here
	app.assertStorage(t, "new secret for another address", http.MethodPost, storageTest, form, "")
	if app.settingsData(t) != before {
		t.Error("a check changed the settings")
	}
}

// The same rule when the settings are saved, or a save would be the way around the check.
func TestStorageSettings_SecretSameEndpoint(t *testing.T) {
	app, b, other := newAccessApp(t), newBucket(t), newBucket(t)
	app.assertStorage(t, "save", http.MethodPut, storageSettings, b.form(), "")

	form := b.form()
	form.Secret = ""
	before := app.settingsData(t)
	for name, change := range otherStorage(other.URL) {
		changed := form
		change(&changed)
		app.assertStorage(t, name, http.MethodPut, storageSettings, changed, "storage_secret_required")
	}
	if app.settingsData(t) != before {
		t.Error("a refused request changed the settings")
	}
	for name, change := range sameStorage {
		changed := form
		change(&changed)
		app.assertStorage(t, name, http.MethodPut, storageSettings, changed, "")
	}
	app.assertStorage(t, "check after that", http.MethodPost, storageTest, form, "")
}

// assertStorage expects 200, or 400 with the code.
func (a accessApp) assertStorage(t *testing.T, step, method, path string, form storageForm, code string) {
	t.Helper()

	want := http.StatusOK
	if code != "" {
		want = http.StatusBadRequest
	}
	if got := a.sendStorage(t, method, path, form); got.status != want || got.Code != code {
		t.Errorf("%s: %d %s, want %d %q", step, got.status, got.body, want, code)
	}
}
