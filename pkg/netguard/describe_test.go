package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"testing"
)

// The errors of Go name the URL, with its token, and the address in the network.
func TestDescribe(t *testing.T) {
	wrap := func(err error) error {
		return fmt.Errorf("send: %w", &url.Error{Op: "Post", URL: "https://hook.example/token", Err: err})
	}
	for want, err := range map[string]error{
		"forbidden address":                       wrap(forbiddenHost("hook.example")),
		"no answer in time":                       wrap(context.DeadlineExceeded),
		"the name of the host cannot be resolved": wrap(&net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "hook.example"}}),
		"the connection failed":                   wrap(&net.OpError{Op: "dial", Addr: &net.TCPAddr{IP: net.IPv4(10, 0, 5, 7), Port: 80}, Err: errors.New("connection refused")}),
	} {
		got := Describe(err)
		if got.Error() != want || strings.Contains(got.Error(), "token") {
			t.Errorf("Describe(%v) = %v, want %q", err, got, want)
		}
		if errors.Is(got, ErrForbidden) != errors.Is(err, ErrForbidden) {
			t.Errorf("Describe(%v) loses or invents ErrForbidden", err)
		}
	}
}
