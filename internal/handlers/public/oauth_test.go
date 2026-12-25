package handlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/storage/redis"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The address of an archived user is taken, though nobody can sign in with it.
func TestOAuthCallback_EmailTaken(t *testing.T) {
	pool := useTestDB(t)
	testutil.UseRedis(t)
	if _, err := pool.Exec(t.Context(), `UPDATE "user" SET archived_at = now() WHERE id = $1`, testutil.User1.ID); err != nil {
		t.Fatalf("archive user: %v", err)
	}
	prev := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prev })

	for provider, c := range map[string]struct {
		handler fiber.Handler
		id      string
	}{"google": {GoogleCallback, `"1"`}, "github": {GitHubCallback, `1`}} {
		// The provider answers every request with a token and a profile.
		http.DefaultTransport = roundTripper(func(*http.Request) (*http.Response, error) {
			body := `{"access_token":"a","id":` + c.id + `,"name":"User One","email":"` + testutil.User1.Email + `"}`
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		if err := redis.Conn.Set("oauth_state:s", provider, time.Minute); err != nil {
			t.Fatalf("store state: %v", err)
		}

		app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
		app.Get("/", c.handler)
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?code=c&state=s", nil), testutil.WaitForHandler)
		if err != nil {
			t.Fatalf("%s: app.Test: %v", provider, err)
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("%s: read body: %v", provider, err)
		}
		if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), `"code":"email_taken"`) {
			t.Errorf("%s: %d %s, want 400 email_taken", provider, resp.StatusCode, body)
		}
	}
}
