package testutil

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// OIDC client of the stub provider.
const (
	OIDCClientID     = "firmisto"
	OIDCClientSecret = "client-s3cret"
)

// OIDCProvider is a stub of an OpenID Connect provider: discovery, keys and the token endpoint,
// which checks the secret of the client and PKCE.
type OIDCProvider struct {
	Issuer string

	key   *rsa.PrivateKey
	mu    sync.Mutex
	codes map[string]oidcGrant
}

type oidcGrant struct {
	challenge string
	claims    jwt.MapClaims
}

// NewOIDCProvider starts the stub for the time of the test.
func NewOIDCProvider(t *testing.T) *OIDCProvider {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	p := &OIDCProvider{key: key, codes: map[string]oidcGrant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{
			"issuer": p.Issuer, "authorization_endpoint": p.Issuer + "/authorize", "token_endpoint": p.Issuer + "/token",
			"jwks_uri": p.Issuer + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "test",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("POST /token", p.token)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	p.Issuer = server.URL
	return p
}

// Authorize stands for the person who signs in at the address that Firmisto has sent them to. It
// returns the code and the state of the way back. claims go into the ID token over the usual ones.
func (p *OIDCProvider) Authorize(t *testing.T, address string, claims map[string]any) (code, state string) {
	t.Helper()

	u, err := url.Parse(address)
	if err != nil {
		t.Fatalf("parse the address of the provider: %v", err)
	}
	q := u.Query()
	if u.Path != "/authorize" || q.Get("client_id") != OIDCClientID || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("address of the provider = %s", address)
	}
	all := jwt.MapClaims{
		"iss": p.Issuer, "aud": OIDCClientID, "nonce": q.Get("nonce"),
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
	}
	if q.Get("max_age") != "" { // a provider that is asked for a new sign-in says when it was
		all["auth_time"] = time.Now().Unix()
	}
	maps.Copy(all, claims)
	code = rand.Text()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.codes[code] = oidcGrant{challenge: q.Get("code_challenge"), claims: all}
	return code, q.Get("state")
}

func (p *OIDCProvider) token(w http.ResponseWriter, r *http.Request) {
	id, secret, ok := r.BasicAuth()
	if !ok {
		id, secret = r.PostFormValue("client_id"), r.PostFormValue("client_secret")
	}
	p.mu.Lock()
	grant, found := p.codes[r.PostFormValue("code")]
	delete(p.codes, r.PostFormValue("code"))
	p.mu.Unlock()

	sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if id != OIDCClientID || secret != OIDCClientSecret || !found || base64.RawURLEncoding.EncodeToString(sum[:]) != grant.challenge {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, grant.claims)
	token.Header["kid"] = "test"
	signed, err := token.SignedString(p.key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"access_token": "unused", "token_type": "Bearer", "id_token": signed})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
