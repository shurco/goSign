package netguard

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/testutil"
)

const (
	host    = "hook.example"
	timeout = 10 * time.Second
)

var loopback = netip.MustParsePrefix("127.0.0.0/8")

// newReceiver starts a server on 127.0.0.1. It returns its address under the name host
// and the number of requests it got.
func newReceiver(t *testing.T, h http.HandlerFunc) (string, *atomic.Int32) {
	t.Helper()

	hits := new(atomic.Int32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if h != nil {
			h(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return strings.Replace(server.URL, "127.0.0.1", host, 1), hits
}

func get(t *testing.T, client *http.Client, address string) (*http.Response, error) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := client.Do(req)
	if err == nil {
		t.Cleanup(func() { _ = resp.Body.Close() })
	}
	return resp, err
}

// The environment is read once in a process, so this test must be the first that would read it.
func TestNetguard_ProxyEnvIgnored(t *testing.T) {
	proxy, proxied := newReceiver(t, nil)
	for _, name := range []string{"HTTP_PROXY", "http_proxy"} {
		t.Setenv(name, proxy)
	}
	for _, name := range []string{"NO_PROXY", "no_proxy"} {
		t.Setenv(name, "")
	}
	testutil.UseDNS(t, map[string][]string{host: {"127.0.0.1"}})
	address, hits := newReceiver(t, nil)

	if _, err := get(t, Client(Public.Allow(loopback), timeout), address); err != nil {
		t.Fatalf("get: %v", err)
	}
	if proxied.Load() != 0 || hits.Load() != 1 {
		t.Errorf("the proxy got %d requests and the receiver %d, want 0 and 1", proxied.Load(), hits.Load())
	}
}

// A name that was public when the address was saved leads into the network when it is used.
func TestNetguard_Rebinding(t *testing.T) {
	hosts := map[string][]string{host: {"8.8.8.8"}}
	testutil.UseDNS(t, hosts)
	address, hits := newReceiver(t, nil)
	if err := CheckURL(t.Context(), address, Public); err != nil {
		t.Fatalf("CheckURL: %v", err)
	}

	client := Client(Public, timeout)
	for _, internal := range []string{"127.0.0.1", "::ffff:127.0.0.1", "0.0.0.0"} {
		hosts[host] = []string{internal}
		_, err := get(t, client, address)
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("%s: get = %v, want ErrForbidden", internal, err)
		}
		if text := err.Error(); !strings.Contains(text, host) || strings.Contains(text, internal) {
			t.Errorf("%s: the error must have the name and not the address: %v", internal, err)
		}
	}
	if hits.Load() != 0 {
		t.Errorf("the receiver got %d requests", hits.Load())
	}
}

func TestNetguard_RedirectBlocked(t *testing.T) {
	testutil.UseDNS(t, map[string][]string{host: {"127.0.0.1"}})
	target, targetHits := newReceiver(t, nil)
	address, _ := newReceiver(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target, http.StatusTemporaryRedirect)
	})

	resp, err := get(t, Client(Public.Allow(loopback), timeout), address)
	if err != nil || resp.StatusCode != http.StatusTemporaryRedirect {
		t.Errorf("get = %v, %v, want the redirect itself", resp, err)
	}
	if targetHits.Load() != 0 {
		t.Error("the client followed the redirect")
	}
}

func TestNetguard_AllowedNet(t *testing.T) {
	// Only the second address of the name is allowed. The system keeps this order.
	testutil.UseDNS(t, map[string][]string{host: {"127.0.0.2", "127.0.0.1"}})
	address, hits := newReceiver(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	policy := Public.Allow(netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("127.0.0.1/32"))

	if err := CheckURL(t.Context(), address, policy); err != nil {
		t.Errorf("CheckURL: %v", err)
	}
	if _, err := get(t, Client(policy, timeout), address); err != nil || hits.Load() != 1 {
		t.Errorf("get = %v, %d requests, want 1", err, hits.Load())
	}
	if _, err := get(t, Client(Public, timeout), address); !errors.Is(err, ErrForbidden) {
		t.Errorf("without the network: get = %v, want ErrForbidden", err)
	}
}

// The allowed address does not answer now. A later attempt can succeed, so the error is not final.
func TestNetguard_AllowedAddressDown(t *testing.T) {
	testutil.UseDNS(t, map[string][]string{host: {"127.0.0.2", "127.0.0.1"}})
	server := httptest.NewServer(nil)
	address := strings.Replace(server.URL, "127.0.0.1", host, 1)
	server.Close()

	_, err := get(t, Client(Public.Allow(netip.MustParsePrefix("127.0.0.1/32")), timeout), address)
	if err == nil || errors.Is(err, ErrForbidden) || strings.Contains(err.Error(), "127.0.0.2") {
		t.Errorf("get = %v, want an error that is not ErrForbidden and does not show 127.0.0.2", err)
	}
}

// An address that was saved before the check existed is refused when it is used.
func TestNetguard_ClientChecksURL(t *testing.T) {
	testutil.UseDNS(t, map[string][]string{host: {"127.0.0.1"}})
	address, hits := newReceiver(t, nil)
	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	parsed.User = url.UserPassword("user", "secret-password")

	client := Client(Public.Allow(loopback), timeout)
	for _, address := range []string{parsed.String(), "ftp://" + host, "http://:80"} {
		if _, err := get(t, client, address); !errors.Is(err, ErrForbidden) || strings.Contains(err.Error(), "secret-password") {
			t.Errorf("%s: get = %v, want ErrForbidden without the password", address, err)
		}
	}
	if hits.Load() != 0 {
		t.Errorf("the receiver got %d requests", hits.Load())
	}
}

// The default transport belongs to the whole process: whoever replaces it or gives it its own dial
// function must not change where these clients connect.
func TestNetguard_IgnoresDefaultTransport(t *testing.T) {
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	address, hits := newReceiver(t, nil)
	address = strings.Replace(address, host, "127.0.0.1", 1)

	open := previous.(*http.Transport).Clone()
	open.DialTLSContext = (&net.Dialer{}).DialContext
	for name, replaced := range map[string]http.RoundTripper{
		"another type":       http.NewFileTransport(http.Dir(t.TempDir())),
		"with a dial of TLS": open,
	} {
		http.DefaultTransport = replaced
		for _, scheme := range []string{"http", "https"} {
			if _, err := get(t, Client(Public, timeout), strings.Replace(address, "http", scheme, 1)); !errors.Is(err, ErrForbidden) {
				t.Errorf("%s, %s: %v, want ErrForbidden", name, scheme, err)
			}
		}
	}
	if hits.Load() != 0 {
		t.Errorf("%d requests reached the receiver", hits.Load())
	}
}
