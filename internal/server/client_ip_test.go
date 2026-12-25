package server

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/shurco/gosign/internal/testutil"
)

// app.Test sends every request from 0.0.0.0: the address of a client that connects directly,
// or of the proxy next to the server. The clients are from 203.0.113.0/24 and 2001:db8:c::/48,
// a forged address is 6.6.6.6.
func TestClientIP(t *testing.T) {
	const (
		nginx = "0.0.0.0/32"
		outer = "198.51.100.7/32"
	)

	tests := []struct {
		name    string
		trusted []string
		headers []string // the lines of X-Forwarded-For
		want    string
	}{
		{"direct", nil, nil, "0.0.0.0"},
		{"direct, forged", nil, []string{"6.6.6.6"}, "0.0.0.0"},
		{"direct, forged, another proxy is trusted", []string{outer}, []string{"6.6.6.6"}, "0.0.0.0"},
		{"direct, forged with the address of a proxy", []string{outer}, []string{"6.6.6.6, 198.51.100.7"}, "0.0.0.0"},

		{"one proxy", []string{nginx}, []string{"203.0.113.9"}, "203.0.113.9"},
		{"one proxy, no header", []string{nginx}, nil, "0.0.0.0"},
		{"one proxy, forged", []string{nginx}, []string{"6.6.6.6, 203.0.113.9"}, "203.0.113.9"},
		{"one proxy, forged with the address of a proxy", []string{nginx}, []string{"6.6.6.6, 0.0.0.0, 203.0.113.9"}, "203.0.113.9"},
		{"one proxy, forged in a line of its own", []string{nginx}, []string{"6.6.6.6", "203.0.113.9"}, "203.0.113.9"},

		{"two proxies", []string{nginx, outer}, []string{"203.0.113.9, 198.51.100.7"}, "203.0.113.9"},
		{"two proxies, forged", []string{nginx, outer}, []string{"6.6.6.6, 203.0.113.9, 198.51.100.7"}, "203.0.113.9"},
		{"two proxies, forged in a line of its own", []string{nginx, outer}, []string{"6.6.6.6", "203.0.113.9", "198.51.100.7"}, "203.0.113.9"},
		{"two proxies in one subnet, forged", []string{nginx, "198.51.100.0/24"}, []string{"6.6.6.6, 203.0.113.9, 198.51.100.8"}, "203.0.113.9"},
		{"two proxies, the outer one is not trusted", []string{nginx}, []string{"203.0.113.9, 198.51.100.7"}, "198.51.100.7"},

		{"garbage", []string{nginx}, []string{"unknown"}, "0.0.0.0"},
		{"empty", []string{nginx}, []string{""}, "0.0.0.0"},
		{"garbage from the client", []string{nginx}, []string{"', 203.0.113.9"}, "203.0.113.9"},
		{"nothing before the address", []string{nginx}, []string{", 203.0.113.9"}, "203.0.113.9"},
		// What stands before garbage came from nobody knows whom.
		{"forged before garbage", []string{nginx}, []string{"6.6.6.6, unknown"}, "0.0.0.0"},
		{"forged before an address with a port", []string{nginx, outer}, []string{"6.6.6.6, 203.0.113.9:4711, 198.51.100.7"}, "198.51.100.7"},

		{"IPv6", []string{nginx}, []string{"6.6.6.6, 2001:DB8:c::9"}, "2001:db8:c::9"},
		{"IPv6, two proxies", []string{nginx, "2001:db8:a::/48"}, []string{"6.6.6.6, 2001:db8:c::9, 2001:db8:a::1"}, "2001:db8:c::9"},
		{"IPv6 with a zone", []string{nginx}, []string{"6.6.6.6, fe80::1%eth0"}, "fe80::1"},
		{"IPv4 in IPv6", []string{nginx}, []string{"6.6.6.6, ::ffff:203.0.113.9"}, "203.0.113.9"},
		{"IPv4 in IPv6, two proxies", []string{nginx, outer}, []string{"6.6.6.6, 203.0.113.9, ::ffff:198.51.100.7"}, "203.0.113.9"},
	}

	d := testDeps(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d.cfg.TrustedProxies = nil
			for _, proxy := range tt.trusted {
				d.cfg.TrustedProxies = append(d.cfg.TrustedProxies, netip.MustParsePrefix(proxy))
			}
			app := accessApp{App: newApp(d), pool: d.pool, notifications: d.notifications}
			doc := app.newDocument(t, as(t, testutil.AdminUser, ""), fixtureTemplate, 3)

			req := httptest.NewRequest(http.MethodPost, "/v1/public/sign/"+doc.Links[0].Slug+"/open", nil)
			for _, line := range tt.headers {
				req.Header.Add("X-Forwarded-For", line)
			}
			req.Header.Set("X-Real-IP", "6.6.6.6")
			if _, err := app.Test(req, testutil.WaitForHandler); err != nil {
				t.Fatalf("app.Test: %v", err)
			}

			var got string
			err := app.pool.QueryRow(t.Context(), `
				SELECT host(ip) FROM event WHERE type = 'submitter.opened' AND resource_id = $1
			`, doc.ID).Scan(&got)
			if err != nil || got != tt.want {
				t.Errorf("address in the history = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}
