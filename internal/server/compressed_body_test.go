package server

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"testing"
)

// Anybody can send a file to be checked, so a small request must not become a large one in memory.
func TestVerifyAPI_CompressedBody(t *testing.T) {
	app := newAccessApp(t)
	body := formWith(t, "document", "a.pdf", contractPDF(), nil)

	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	if _, err := w.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	// The helper takes the type of the content from the body, which gzip hides.
	got := app.send(t, auth{}, http.MethodPost, "/v1/verify/pdf", packed.String(),
		"Content-Type", contentType(body), "Content-Encoding", "gzip")
	assertAnswer(t, "compressed", got, http.StatusUnsupportedMediaType, "validation_failed")
	assertAnswer(t, "plain", app.send(t, auth{}, http.MethodPost, "/v1/verify/pdf", body), http.StatusOK, "")
}
