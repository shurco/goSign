package middleware

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/storage/redis"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

const testKey = "rate:test:key"

func limitedApp(limit int) *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Use(RateLimit("test", limit, time.Minute, func(fiber.Ctx) string { return "key" }))
	app.Get("/", func(c fiber.Ctx) error { return c.SendStatus(http.StatusOK) })
	return app
}

func get(t *testing.T, app *fiber.App, headers ...string) (*http.Response, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := app.Test(req, testutil.WaitForHandler)
	if err != nil {
		t.Errorf("app.Test: %v", err)
		return &http.Response{}, ""
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Errorf("read body: %v", err)
	}
	return resp, string(body)
}

// left is the lifetime of the counter; it is negative without one.
func left(t *testing.T, key string) time.Duration {
	t.Helper()
	ttl, err := redis.Conn.Client().PTTL(t.Context(), key).Result()
	if err != nil {
		t.Fatalf("PTTL %s: %v", key, err)
	}
	return ttl
}

func TestRateLimit_TwoServers(t *testing.T) {
	testutil.NewTestRedis(t)
	servers := []*fiber.App{limitedApp(4), limitedApp(4)}

	for i := range 4 {
		if resp, body := get(t, servers[i%2]); resp.StatusCode != http.StatusOK {
			t.Errorf("request %d: %d %s, want 200", i+1, resp.StatusCode, body)
		}
	}
	for i, server := range servers {
		resp, body := get(t, server)
		seconds, err := strconv.Atoi(resp.Header.Get("Retry-After"))
		if resp.StatusCode != http.StatusTooManyRequests || err != nil || seconds < 1 || seconds > 60 {
			t.Errorf("server %d: %d, Retry-After %q, want 429 and up to 60 seconds", i+1, resp.StatusCode, resp.Header.Get("Retry-After"))
		}
		if !strings.Contains(body, `"success":false`) || !strings.Contains(body, `"code":"rate_limited"`) {
			t.Errorf("server %d: body = %s", i+1, body)
		}
	}

	// The window has ended.
	if _, err := redis.Conn.Delete(t.Context(), testKey); err != nil {
		t.Fatal(err)
	}
	if resp, _ := get(t, servers[0]); resp.StatusCode != http.StatusOK {
		t.Errorf("next window: %d, want 200", resp.StatusCode)
	}
}

func TestRateLimit_Concurrent(t *testing.T) {
	testutil.NewTestRedis(t)
	const limit = 30
	app := limitedApp(limit)

	var passed, refused atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			switch resp, _ := get(t, app); resp.StatusCode {
			case http.StatusOK:
				passed.Add(1)
			case http.StatusTooManyRequests:
				refused.Add(1)
			}
		})
	}
	wg.Wait()

	if passed.Load() != limit || refused.Load() != 100-limit {
		t.Errorf("%d passed and %d were refused, want %d and %d", passed.Load(), refused.Load(), limit, 100-limit)
	}
	if ttl := left(t, testKey); ttl <= 0 || ttl > time.Minute {
		t.Errorf("the counter lives for %v, want up to a minute", ttl)
	}
}

// A counter without an expiry would lock its owner out for ever.
func TestLimit_KeysExpire(t *testing.T) {
	testutil.NewTestRedis(t)
	limit := Limit{Name: "test", Max: 1, Window: time.Minute}

	limit.GiveBack(t.Context(), "key") // the window has ended meanwhile
	if ttl := left(t, testKey); ttl != -2 {
		t.Errorf("a counter given back after its window: PTTL = %v, want no such key", ttl)
	}

	if err := redis.Conn.Set(testKey, 7, 0); err != nil {
		t.Fatal(err)
	}
	if wait := limit.Count(t.Context(), "key"); wait <= 0 || wait > time.Minute {
		t.Errorf("wait = %v, want up to a minute", wait)
	}
	if ttl := left(t, testKey); ttl <= 0 {
		t.Errorf("a counter without an expiry did not get one: %v", ttl)
	}

	limit.Reset(t.Context(), "key")
	for range 3 { // a request that is given back leaves room for the next one
		if wait := limit.Count(t.Context(), "key"); wait != 0 {
			t.Errorf("wait = %v, want 0", wait)
		}
		limit.GiveBack(t.Context(), "key")
	}
}

func TestRateLimit_RedisDown(t *testing.T) {
	prevConn, prevLog := redis.Conn, logging.Log
	var log bytes.Buffer
	logger := zerolog.New(&log)
	logging.Log = &logging.Logger{Logger: &logger}
	conn := redis.New(t.Context(), "127.0.0.1:1", "")
	redisDownWarnedAt.Store(0)
	t.Cleanup(func() {
		_ = conn.Close()
		redis.Conn, logging.Log = prevConn, prevLog
		redisDownWarnedAt.Store(0)
	})

	app := limitedApp(1)
	for i := range 3 {
		if resp, body := get(t, app); resp.StatusCode != http.StatusOK {
			t.Errorf("request %d: %d %s, want 200", i+1, resp.StatusCode, body)
		}
	}
	if lines := strings.Count(log.String(), "\n"); lines != 1 {
		t.Errorf("%d lines in the log, want 1 a minute: %s", lines, log.String())
	}
}

// A Redis that takes the connection and then says nothing must not hold a request for long.
func TestLimit_RedisSilent(t *testing.T) {
	silent, err := net.Listen("tcp", "127.0.0.1:0") // the kernel takes connections that nobody accepts
	if err != nil {
		t.Fatal(err)
	}
	prev := redis.Conn
	conn := redis.New(t.Context(), silent.Addr().String(), "")
	t.Cleanup(func() {
		_ = conn.Close()
		_ = silent.Close()
		redis.Conn = prev
	})

	limit := Limit{Name: "test", Max: 1, Window: time.Minute}
	for name, call := range map[string]func(){
		"Count":    func() { limit.Count(t.Context(), "key") },
		"GiveBack": func() { limit.GiveBack(t.Context(), "key") },
		"Reset":    func() { limit.Reset(t.Context(), "key") },
	} {
		start := time.Now()
		call()
		if took := time.Since(start); took > 5*redisTimeout/2 {
			t.Errorf("%s waited %v, want about %v", name, took, redisTimeout)
		}
	}
}

func TestRateLimit_IPv6Prefix(t *testing.T) {
	app := fiber.New(fiber.Config{
		TrustProxy: true, TrustProxyConfig: fiber.TrustProxyConfig{Proxies: []string{"0.0.0.0"}},
		ProxyHeader: fiber.HeaderXForwardedFor, EnableIPValidation: true,
	})
	app.Get("/", func(c fiber.Ctx) error { return c.SendString(ClientNetwork(c)) })

	for address, want := range map[string]string{
		"2001:db8:c:1::9":                  "2001:db8:c:1::/64",
		"2001:db8:c:1:ffff:ffff:ffff:ffff": "2001:db8:c:1::/64",
		"2001:db8:c:2::9":                  "2001:db8:c:2::/64",
		"203.0.113.9":                      "203.0.113.9/32",
		"203.0.113.10":                     "203.0.113.10/32",
	} {
		if _, got := get(t, app, fiber.HeaderXForwardedFor, address); got != want {
			t.Errorf("%s counts as %q, want %q", address, got, want)
		}
	}
}

// An office has one address, so a token of this server counts for its user.
func TestRefreshKey(t *testing.T) {
	refresh, _, err := NewToken(TokenRefresh, "ann", "org", 1)
	if err != nil {
		t.Fatal(err)
	}
	access, _, err := NewToken(TokenAccess, "ann", "org", 1)
	if err != nil {
		t.Fatal(err)
	}
	app := fiber.New()
	app.Post("/", func(c fiber.Ctx) error { return c.SendString(RefreshKey(c)) })

	for body, want := range map[string]string{
		`{"refresh_token":"` + refresh + `"}`: "user:ann",
		`{"refresh_token":"` + access + `"}`:  "0.0.0.0/32",
		`{"refresh_token":"made up"}`:         "0.0.0.0/32",
		`not JSON`:                            "0.0.0.0/32",
	} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if got, _ := io.ReadAll(resp.Body); string(got) != want {
			t.Errorf("%.40s: counts as %q, want %q", body, got, want)
		}
	}
}
