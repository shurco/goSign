package handlers

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/storage/redis"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

func TestExchangeCode_SecretsInBody(t *testing.T) {
	var query, body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		body = r.PostForm.Encode()
		_, _ = w.Write([]byte(`{"access_token":"a"}`))
	}))
	cfg := &OAuthConfig{ClientID: "id", ClientSecret: "s3cret", RedirectURL: "https://api.example.com/back", TokenURL: server.URL}

	got, err := exchangeCodeForToken(cfg, "one-time")
	if err != nil || got.AccessToken != "a" {
		t.Fatalf("exchange: %+v, %v", got, err)
	}
	const want = "client_id=id&client_secret=s3cret&code=one-time&grant_type=authorization_code&redirect_uri=https%3A%2F%2Fapi.example.com%2Fback"
	if query != "" || body != want {
		t.Errorf("query = %q, body = %q, want everything in the body", query, body)
	}

	server.Close() // the connection is refused from now on
	_, err = exchangeCodeForToken(cfg, "one-time")
	if err == nil || strings.Contains(err.Error(), "s3cret") || strings.Contains(err.Error(), "one-time") {
		t.Errorf("error = %v, want one without the secret and the code", err)
	}
}

func TestOAuthCallback_LogHidesCode(t *testing.T) {
	testutil.UseRedis(t)
	var log bytes.Buffer
	logger, previous := zerolog.New(&log), logging.Log
	logging.Log = &logging.Logger{Logger: &logger}
	t.Cleanup(func() { logging.Log = previous })
	transport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = transport })
	http.DefaultTransport = roundTripper(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	})

	for provider, c := range oauthProviders {
		log.Reset()
		if err := redis.Conn.Set("oauth_state:s", provider, time.Minute); err != nil {
			t.Fatalf("store state: %v", err)
		}
		app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
		app.Get("/", c.callback)
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/?code=one-time&state=s", nil), testutil.WaitForHandler)
		if err != nil {
			t.Fatalf("%s: app.Test: %v", provider, err)
		}
		if got := log.String(); resp.StatusCode != http.StatusInternalServerError || !strings.Contains(got, "connection refused") || strings.Contains(got, "one-time") {
			t.Errorf("%s: %d, log = %s, want the failure without the code", provider, resp.StatusCode, got)
		}
	}
}
