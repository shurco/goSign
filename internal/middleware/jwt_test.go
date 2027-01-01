package middleware

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/models"
)

func TestNewToken_RoundTrip(t *testing.T) {
	seen := map[string]bool{}
	for _, typ := range []string{TokenAccess, TokenRefresh} {
		for range 2 {
			raw, id, err := NewToken(typ, "user", "org", "sid")
			if err != nil {
				t.Fatalf("new %s token: %v", typ, err)
			}
			claims, err := ParseToken(raw, typ)
			if err != nil {
				t.Fatalf("parse %s token: %v", typ, err)
			}
			if claims.Subject != "user" || claims.OrgID != "org" || claims.SessionID != "sid" || claims.ID != id {
				t.Errorf("%s: claims = %+v", typ, claims)
			}
			if _, err := uuid.Parse(id); err != nil || seen[id] {
				t.Errorf("%s: jti = %q, want a new UUID", typ, id)
			}
			seen[id] = true
		}
	}
}

func TestParseToken_Refuses(t *testing.T) {
	sign := func(method jwt.SigningMethod, key any, change func(c *Claims)) string {
		t.Helper()
		claims := Claims{Type: TokenAccess, OrgID: "org", SessionID: "sid", RegisteredClaims: jwt.RegisteredClaims{
			Subject: "user", ID: "id", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		}}
		change(&claims)
		raw, err := jwt.NewWithClaims(method, claims).SignedString(key)
		if err != nil {
			t.Fatalf("sign: %v", err)
		}
		return raw
	}
	same := func(*Claims) {}

	if _, err := ParseToken(sign(jwt.SigningMethodHS256, signingKey(), same), TokenAccess); err != nil {
		t.Fatalf("a good token is refused: %v", err)
	}
	for name, raw := range map[string]string{
		"empty":                 "",
		"not a token":           "abc",
		"no signature":          sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, same),
		"HS512":                 sign(jwt.SigningMethodHS512, signingKey(), same),
		"another key":           sign(jwt.SigningMethodHS256, []byte("another"), same),
		"expired":               sign(jwt.SigningMethodHS256, signingKey(), func(c *Claims) { c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute)) }),
		"without an expiry":     sign(jwt.SigningMethodHS256, signingKey(), func(c *Claims) { c.ExpiresAt = nil }),
		"another type":          sign(jwt.SigningMethodHS256, signingKey(), func(c *Claims) { c.Type = TokenRefresh }),
		"issued before the typ": sign(jwt.SigningMethodHS256, signingKey(), func(c *Claims) { c.Type = "" }),
	} {
		if claims, err := ParseToken(raw, TokenAccess); err == nil {
			t.Errorf("%s: accepted, claims = %+v", name, claims)
		}
	}
}

// oneKey is a validator that knows one API key.
type oneKey struct{ models.APIKey }

func (k oneKey) ValidateAPIKey(context.Context, string) (*models.APIKey, error) {
	return &k.APIKey, nil
}
func (oneKey) UpdateLastUsed(context.Context, string, string) error { return nil }

// The journal of a document names the key.
func TestKeyPrincipal_ID(t *testing.T) {
	previous := apiKeyValidator
	SetAPIKeyValidator(oneKey{models.APIKey{ID: "key-1", OrganizationID: "org", Enabled: true}})
	t.Cleanup(func() { SetAPIKeyValidator(previous) })

	got, err := keyPrincipal(t.Context(), "secret")
	if want := (authz.Principal{OrgID: "org", Kind: authz.KindAPIKey, KeyID: "key-1"}); err != nil || got != want {
		t.Errorf("principal = %+v, %v, want %+v", got, err, want)
	}
}
