package trust

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseTL_CancelStopsDownload(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	if err := parseTL(ctx, DefaultTrustList, srv.URL); err == nil {
		t.Fatal("expected an error from the cancelled download")
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("download outlived its context: %s", took)
	}
}
