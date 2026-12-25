package netguard

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shurco/gosign/internal/testutil"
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

func TestNetguard_Addresses(t *testing.T) {
	const (
		nowhere  = 0
		public   = 1
		internal = 2
	)
	tests := []struct {
		addr string
		want int // the policies that allow the address
	}{
		{"8.8.8.8", public | internal},
		{"9.255.255.255", public | internal},
		{"11.0.0.0", public | internal},
		{"100.63.255.255", public | internal},
		{"100.128.0.0", public | internal},
		{"172.15.255.255", public | internal},
		{"172.32.0.0", public | internal},
		{"223.255.255.255", public | internal},
		{"::ffff:8.8.8.8", public | internal},
		{"64:ff9b::808:808", public | internal}, // how a network without IPv4 reaches 8.8.8.8
		{"2606:4700:4700::1111", public | internal},

		{"0.0.0.0", internal}, // the system connects to itself
		{"0.1.2.3", internal},
		{"127.0.0.1", internal},
		{"127.255.255.254", internal},
		{"10.0.0.1", internal},
		{"172.16.0.1", internal},
		{"172.31.255.255", internal},
		{"192.168.1.1", internal},
		{"100.64.0.1", internal},
		{"100.127.255.255", internal},
		{"169.254.1.1", internal},
		{"192.0.0.8", internal},
		{"192.0.2.1", internal},
		{"192.88.99.1", internal},
		{"198.18.0.1", internal},
		{"198.51.100.1", internal},
		{"203.0.113.1", internal},
		{"224.0.0.1", internal},
		{"239.255.255.250", internal},
		{"240.0.0.1", internal},
		{"255.255.255.255", internal},
		{"::", internal},
		{"::1", internal},
		{"::7f00:1", internal},
		{"::ffff:127.0.0.1", internal},
		{"::ffff:0:7f00:1", internal},
		{"::ffff:10.0.0.1", internal},
		{"64:ff9b::7f00:1", internal},
		{"64:ff9b::a00:1", internal},
		{"64:ff9b:1::808:808", internal},
		{"100::1", internal},
		{"2001::1", internal},
		{"2001:db8::1", internal},
		{"2002:7f00:1::1", internal},
		{"2002:808:808::1", internal},
		{"3fff::1", internal},
		{"5f00::1", internal},
		{"fc00::1", internal},
		{"fd12:3456::1", internal},
		{"fe80::1", internal},
		{"fe80::1%25lo0", internal},
		{"fec0::1", internal},
		{"ff02::1", internal},

		{"169.254.169.254", nowhere},
		{"169.254.170.2", nowhere},
		{"169.254.170.23", nowhere},
		{"169.254.42.42", nowhere},
		{"169.254.0.23", nowhere},
		{"100.100.100.200", nowhere},
		{"168.63.129.16", nowhere},
		{"192.0.0.192", nowhere},
		{"fd00:ec2::254", nowhere},
		{"fd00:ec2::23", nowhere},
		{"fd20:ce::254", nowhere},
		{"fd00:42::42", nowhere},
		{"fe80::a9fe:a9fe%25eth0", nowhere},
		{"169.254.169.252", nowhere},
		{"169.254.10.10", nowhere},
		{"100.96.0.96", nowhere},
		{"fd00:c1::a9fe:a9fe", nowhere},
		{"fd00:a9fe:a9fe::1", nowhere},
		{"fd00:100::100:200", nowhere},
		{"::ffff:169.254.169.254", nowhere},
		{"::ffff:0:a9fe:a9fe", nowhere},
		{"::a9fe:a9fe", nowhere},
		{"64:ff9b::a9fe:a9fe", nowhere},
		{"64:ff9b:1::a9fe:a9fe", nowhere},
		{"2002:a9fe:a9fe::1", nowhere},
	}
	everything := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0")}
	for _, tt := range tests {
		t.Run(tt.addr, func(t *testing.T) {
			address := "http://" + tt.addr + ":8080/hook"
			if strings.Contains(tt.addr, ":") {
				address = "http://[" + tt.addr + "]:8080/hook"
			}
			for _, policy := range []struct {
				name string
				Policy
				want bool
			}{
				{"Public", Public, tt.want&public != 0},
				{"Internal", Internal, tt.want&internal != 0},
				// What the administrator allows never opens the metadata.
				{"Public with allowed networks", Public.Allow(everything...), tt.want != nowhere},
				{"Internal with allowed networks", Internal.Allow(everything...), tt.want != nowhere},
			} {
				err := CheckURL(t.Context(), address, policy.Policy)
				if policy.want && err != nil || !policy.want && !errors.Is(err, ErrForbidden) {
					t.Errorf("%s: CheckURL = %v, want allowed = %v", policy.name, err, policy.want)
				}
			}
		})
	}
}

func TestNetguard_CheckURL(t *testing.T) {
	testutil.UseDNS(t, map[string][]string{
		"public.example":  {"8.8.8.8", "2606:4700:4700::1111"},
		"private.example": {"10.0.0.5", "fd12::5"},
		"mixed.example":   {"10.0.0.5", "8.8.8.8"},
	})
	tests := []struct {
		address string
		allowed bool
	}{
		{"https://public.example/hook?a=b", true},
		{"HTTP://public.example:8080", true},
		{"https://mixed.example", true},   // the public address is used
		{"https://unknown.example", true}, // checked again before every connection
		{"https://private.example/hook", false},
		{"http://localhost:8088", false},
		{"https://user@public.example", false},
		{"https://user:secret-password@public.example", false},
		{"ftp://public.example", false},
		{"file:///etc/passwd", false},
		{"//public.example", false},
		{"public.example", false},
		{"https://", false},
		{"http://:8088/", false}, // the system connects to itself
		{"http://public.example:port", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.address, func(t *testing.T) {
			err := CheckURL(t.Context(), tt.address, Public)
			if tt.allowed {
				if err != nil {
					t.Errorf("CheckURL = %v", err)
				}
				return
			}
			if !errors.Is(err, ErrForbidden) {
				t.Fatalf("CheckURL = %v, want ErrForbidden", err)
			}
			for _, hidden := range []string{"10.0.0.5", "fd12::5", "127.0.0.1", "secret-password"} {
				if strings.Contains(err.Error(), hidden) {
					t.Errorf("the error shows %q: %v", hidden, err)
				}
			}
		})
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

func TestNetguard_AllowAdds(t *testing.T) {
	first := Public.Allow(netip.MustParsePrefix("10.0.0.0/8"))
	second := first.Allow(netip.MustParsePrefix("192.168.0.0/16"))
	for _, tt := range []struct {
		name, address string
		policy        Policy
		allowed       bool
	}{
		{"the network from before", "http://10.0.0.5", second, true},
		{"the new network", "http://192.168.0.5", second, true},
		{"the first policy did not change", "http://192.168.0.5", first, false},
		{"Public did not change", "http://10.0.0.5", Public, false},
	} {
		if err := CheckURL(t.Context(), tt.address, tt.policy); (err == nil) != tt.allowed {
			t.Errorf("%s: CheckURL = %v, want allowed = %v", tt.name, err, tt.allowed)
		}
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
