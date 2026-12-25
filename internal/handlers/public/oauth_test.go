package handlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/storage/redis"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// oauthProviders are the callbacks with the id of the person, in the type that the provider sends.
var oauthProviders = map[string]struct {
	callback fiber.Handler
	id       string
}{"google": {GoogleCallback, `"1"`}, "github": {GitHubCallback, `1`}}

// oauthSignIn comes back from the provider, which answers every request with a token and a profile.
func oauthSignIn(t *testing.T, provider, email string) (*http.Response, string) {
	t.Helper()

	c := oauthProviders[provider]
	prev := http.DefaultTransport
	defer func() { http.DefaultTransport = prev }()
	http.DefaultTransport = roundTripper(func(*http.Request) (*http.Response, error) {
		body := `{"access_token":"provider-access","refresh_token":"provider-refresh","expires_in":3600,"id":` + c.id + `,"name":"Ann Lee","email":"` + email + `"}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	if err := redis.Conn.Set("oauth_state:s", provider, time.Minute); err != nil {
		t.Fatalf("store state: %v", err)
	}

	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Get("/", c.callback)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?code=c&state=s", nil), testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("%s: app.Test: %v", provider, err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("%s: read body: %v", provider, err)
	}
	return resp, string(body)
}

// The account of the provider finds the same user every time, also when its address has changed.
// The tokens of the provider are not stored.
func TestOAuthCallback_SignInTwice(t *testing.T) {
	for provider := range oauthProviders {
		for name, email := range map[string]string{"new user": "ann@example.com", "user with a password": testutil.User1.Email} {
			t.Run(provider+", "+name, func(t *testing.T) {
				pool := useTestDB(t)
				testutil.UseRedis(t)

				for _, address := range []string{email, "changed@example.com"} {
					resp, body := oauthSignIn(t, provider, address)
					location, err := resp.Location()
					if err != nil || resp.StatusCode != http.StatusTemporaryRedirect {
						t.Fatalf("%s: %d %s, want a redirect to the web app", address, resp.StatusCode, body)
					}
					// A server would log the query, but it never sees the fragment.
					tokens, err := url.ParseQuery(location.Fragment)
					if err != nil || location.Path != "/auth/callback" || location.RawQuery != "" {
						t.Fatalf("%s: %s, %v, want the tokens in the fragment only", address, location, err)
					}
					if _, err := middleware.ParseToken(tokens.Get("refresh_token"), middleware.TokenRefresh); err != nil {
						t.Errorf("%s: refresh token: %v", address, err)
					}
					claims, err := middleware.ParseToken(tokens.Get("access_token"), middleware.TokenAccess)
					if err != nil {
						t.Fatalf("%s: access token: %v", address, err)
					}
					if user, err := queries.DB.GetUserByID(t.Context(), claims.Subject); err != nil || user.Email != email {
						t.Errorf("%s: signed in as %+v, %v, want %s", address, user, err, email)
					}
				}

				var links int
				var rows string
				if err := pool.QueryRow(t.Context(), `SELECT count(*), string_agg(a::text, '') FROM oauth_account a`).Scan(&links, &rows); err != nil {
					t.Fatalf("read links: %v", err)
				}
				if links != 1 || strings.Contains(rows, "provider-") {
					t.Errorf("%d links: %s, want one without the tokens of the provider", links, rows)
				}
			})
		}
	}
}

// The address of an archived user is taken, though nobody can sign in with it.
func TestOAuthCallback_EmailTaken(t *testing.T) {
	pool := useTestDB(t)
	testutil.UseRedis(t)
	if _, err := pool.Exec(t.Context(), `UPDATE "user" SET archived_at = now() WHERE id = $1`, testutil.User1.ID); err != nil {
		t.Fatalf("archive user: %v", err)
	}

	for provider := range oauthProviders {
		resp, body := oauthSignIn(t, provider, testutil.User1.Email)
		if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, `"code":"email_taken"`) {
			t.Errorf("%s: %d %s, want 400 email_taken", provider, resp.StatusCode, body)
		}
	}
}
