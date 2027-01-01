package oidc

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckIssuer(t *testing.T) {
	for issuer, ok := range map[string]bool{
		"https://id.example.com/realms/acme": true,
		"http://localhost:8180/realms/acme":  true,
		"http://id.example.com":              false,
		"https://id.example.com/x?":          false,
		"https://id.example.com/x#":          false,
		"https://user@id.example.com":        false,
	} {
		if err := CheckIssuer(issuer); (err == nil) != ok {
			t.Errorf("CheckIssuer(%q) = %v", issuer, err)
		}
	}
}

// The check of the settings shows the error to the administrator, so it must not carry a page of
// another address, and a redirect must not leave the addresses that an issuer can have.
func TestDiscover_ShowsNothingOfTheAnswer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/away/") {
			http.Redirect(w, r, "http://10.255.255.1/latest", http.StatusFound)
			return
		}
		http.Error(w, "internal secret", http.StatusForbidden)
	}))
	defer server.Close()

	if _, _, err := Discover(t.Context(), server.URL); err == nil || !strings.Contains(err.Error(), "403") || strings.Contains(err.Error(), "internal secret") {
		t.Errorf("a failed answer: %v, want the status alone", err)
	}
	if _, _, err := Discover(t.Context(), server.URL+"/away"); err == nil || !strings.Contains(err.Error(), "https://") {
		t.Errorf("a redirect to another network: %v, want the refusal", err)
	}
}

// A provider is not asked about the name it sends, so what a name may not have is left out.
func TestName(t *testing.T) {
	if got := name(" Ann\x00 \u202eeeL\r\n "); got != "Ann eeL" {
		t.Errorf("name = %q", got)
	}
}
