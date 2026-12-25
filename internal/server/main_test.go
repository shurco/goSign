package server

import (
	"net"
	"os"
	"testing"

	"github.com/shurco/gosign/internal/testutil"
)

// Tests save webhooks with invented names, and no test may ask a real DNS server. This is for
// the whole package: webhooks are delivered in the background, also after the end of a test.
func TestMain(m *testing.M) {
	net.DefaultResolver = testutil.Resolver(nil)
	os.Exit(m.Run())
}
