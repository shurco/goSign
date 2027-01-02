package server

import (
	"net"
	"os"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// Tests save webhooks with invented names, and no test may ask a real DNS server.
func TestMain(m *testing.M) {
	net.DefaultResolver = testutil.Resolver(nil)
	os.Exit(m.Run())
}
