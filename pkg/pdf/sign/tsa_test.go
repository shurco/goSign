package sign

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/digitorus/timestamp"

	"github.com/shurco/firmisto/internal/testutil"
)

// sealWithTSA expects an error of the time service and no file.
func sealWithTSA(t *testing.T, step string, tsa TSA) string {
	t.Helper()

	o := ecOptions()
	o.TSA = &tsa
	sealed, err := Seal(t.Context(), contract(), o)
	if sealed != nil || !errors.Is(err, ErrTSA) {
		t.Fatalf("%s: %d bytes, %v, want no file and ErrTSA", step, len(sealed), err)
	}
	return err.Error()
}

func TestSeal_TSA(t *testing.T) {
	var user, password string
	o := ecOptions()
	if Level(o) != "B-B" {
		t.Errorf("level without a time service = %s", Level(o))
	}
	o.TSA = &TSA{User: "acme", Password: "secret", URL: testutil.NewTSA(t, func(r *http.Request, _ *timestamp.Timestamp) {
		user, password, _ = r.BasicAuth()
	})}
	if Level(o) != "B-T" {
		t.Errorf("level with a time service = %s", Level(o))
	}

	before := time.Now().Truncate(time.Second)
	sealed := mustSeal(t, contract(), o)
	if user != "acme" || password != "secret" {
		t.Errorf("the time service got %q and %q", user, password)
	}
	signature := check(sealed)
	if signature == nil || !signature.Valid || signature.Timestamp == nil {
		t.Fatalf("signature = %+v, want a valid one with a time", signature)
	}
	if at := signature.Timestamp.Time; at.Before(before) || at.After(time.Now()) {
		t.Errorf("time = %s, want now", at)
	}
}

func TestSeal_TSADown(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	if text := sealWithTSA(t, "closed port", TSA{URL: server.URL}); text != ErrTSA.Error()+": no answer" {
		t.Errorf("error = %s", text)
	}

	// The metadata of a cloud and other files are never asked.
	for _, address := range []string{"http://169.254.169.254/", "file:///etc/passwd", ""} {
		sealWithTSA(t, address, TSA{URL: address})
	}
}

// Whoever sits between Firmisto and the service cannot put the time of another document here.
func TestSeal_TSAOtherDigest(t *testing.T) {
	for name, edit := range map[string]func(*timestamp.Timestamp){
		"other digest":   func(ts *timestamp.Timestamp) { ts.HashedMessage = make([]byte, len(ts.HashedMessage)) },
		"no nonce":       func(ts *timestamp.Timestamp) { ts.Nonce = nil },
		"no certificate": func(ts *timestamp.Timestamp) { ts.AddTSACertificate = false },
	} {
		address := testutil.NewTSA(t, func(_ *http.Request, ts *timestamp.Timestamp) { edit(ts) })
		if text := sealWithTSA(t, name, TSA{URL: address}); text != ErrTSA.Error()+": wrong answer" {
			t.Errorf("%s: %s", name, text)
		}
	}
}

func TestSeal_TSAErrorText(t *testing.T) {
	refusal, err := timestamp.CreateErrorResponse(timestamp.Rejection, timestamp.BadRequest)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		status int
		answer string
		want   string
	}{
		{"refused", http.StatusUnauthorized, "hidden (418): non success response (200)", "status 401"},
		{"broken", http.StatusInternalServerError, "hidden", "status 500"},
		{"a page", http.StatusOK, "<html>hidden</html>", "wrong answer"},
		{"no token", http.StatusOK, string(refusal), "wrong answer"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tt.status)
			_, _ = io.WriteString(w, tt.answer)
		}))
		text := sealWithTSA(t, tt.name, TSA{URL: server.URL + "/hidden-path", User: "acme", Password: "hidden-password"})
		server.Close()
		if text != ErrTSA.Error()+": "+tt.want || strings.Contains(text, "hidden") {
			t.Errorf("%s: %s, want %s", tt.name, text, tt.want)
		}
	}
}
