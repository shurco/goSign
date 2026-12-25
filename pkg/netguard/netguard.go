// Package netguard makes outgoing connections to addresses that a user chose, without access
// to the machine itself, its network and the metadata of the cloud (SSRF).
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	dialTimeout   = 30 * time.Second
	lookupTimeout = 5 * time.Second
)

// ErrForbidden marks an address that the policy does not allow. Another attempt gives the
// same answer. The text names the host from the address and never what it resolved to.
var ErrForbidden = errors.New("forbidden address")

// Policy tells where connections may go. The zero value is Public.
type Policy struct {
	internal bool
	allowed  []netip.Prefix
}

var (
	// Public allows only the internet. It is for addresses that users enter.
	Public = Policy{}
	// Internal allows everything except the metadata of clouds. It is for addresses that
	// the administrator of the server enters.
	Internal = Policy{internal: true}
)

// Allow returns the policy that also allows these networks, except the metadata of clouds.
func (p Policy) Allow(nets ...netip.Prefix) Policy {
	p.allowed = slices.Concat(p.allowed, nets)
	return p
}

// Client returns an HTTP client that connects only where the policy allows. It ignores the
// proxy of the environment, which would connect for it unchecked, and returns a redirect as
// the answer. A caller that sets CheckRedirect to follow redirects has every hop checked.
func Client(p Policy, timeout time.Duration) *http.Client {
	// The values of http.DefaultTransport, not a copy of it: any code of the process can replace it or
	// give it a dial function that the policy does not check.
	base := &http.Transport{
		DialContext:           DialContext(p),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	return &http.Client{
		Timeout:       timeout,
		Transport:     &transport{base},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// transport refuses addresses that CheckURL would refuse without DNS.
type transport struct{ *http.Transport }

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := checkForm(req.URL); err != nil {
		if req.Body != nil {
			_ = req.Body.Close() // a RoundTripper has to, also with an error
		}
		return nil, err
	}
	return t.Transport.RoundTrip(req)
}

// DialContext returns a dial function that connects only where the policy allows. It checks
// the address after DNS, right before the connection, so the name cannot change in between.
// From several addresses of a name it uses the allowed ones.
func DialContext(p Policy) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		var tried atomic.Bool // an allowed address
		dialer := net.Dialer{
			Timeout: dialTimeout,
			ControlContext: func(_ context.Context, _, address string, _ syscall.RawConn) error {
				target, err := netip.ParseAddrPort(address)
				if err != nil || !p.allows(target.Addr()) {
					return ErrForbidden
				}
				tried.Store(true)
				return nil
			},
		}

		conn, err := dialer.DialContext(ctx, network, addr)
		if !errors.Is(err, ErrForbidden) {
			return conn, err
		}
		// The dialer reports its first error, with the address in the text.
		host, _, _ := net.SplitHostPort(addr)
		if tried.Load() {
			return nil, fmt.Errorf("cannot connect to %s", host)
		}
		return nil, forbiddenHost(host)
	}
}

// CheckURL tells early, when an address is saved, that the policy does not allow it. Every
// error is ErrForbidden. A name without an answer from DNS passes: it can work later, and
// DialContext checks every connection anyway.
func CheckURL(ctx context.Context, raw string, p Policy) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: it is not a valid URL", ErrForbidden) // err repeats the address with its password
	}
	if err := checkForm(u); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", u.Hostname())
	if err != nil {
		return nil
	}
	for _, addr := range addrs {
		if p.allows(addr) {
			return nil
		}
	}
	return forbiddenHost(u.Hostname())
}

// checkForm checks what is wrong with an address whatever its host is.
func checkForm(u *url.URL) error {
	switch {
	case u.Scheme != "http" && u.Scheme != "https":
		return fmt.Errorf("%w: it must start with http:// or https://", ErrForbidden)
	case u.Hostname() == "":
		return fmt.Errorf("%w: it has no host", ErrForbidden)
	case u.User != nil:
		return fmt.Errorf("%w: it must not have a user name or a password", ErrForbidden)
	default:
		return nil
	}
}

func forbiddenHost(host string) error {
	return fmt.Errorf("%w: %s leads to a local or private network or to the metadata of a cloud", ErrForbidden, host)
}
