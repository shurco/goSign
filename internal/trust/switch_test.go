package trust

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

// With the download off Update asks nobody. The address is on this machine, which the client refuses:
// an error is the proof that it tried.
func TestUpdate_Switch(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	prevDB, prevAddresses, prevSwitch := queries.DB, addresses, config.Data().TrustListDownload
	defer func() { queries.DB, addresses, config.Data().TrustListDownload = prevDB, prevAddresses, prevSwitch }()
	queries.New(testutil.NewTestDB(t))
	addresses = map[string]string{"test": server.URL}

	config.Data().TrustListDownload = false
	if err := Update(t.Context()); err != nil {
		t.Errorf("off: Update() = %v, want nothing done", err)
	}
	config.Data().TrustListDownload = true
	if err := Update(t.Context()); err == nil {
		t.Error("on: Update() = nil, want a try that fails")
	}
}
