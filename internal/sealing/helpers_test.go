package sealing

import (
	"crypto/rsa"
	"errors"
	"net"
	"os"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// No test may ask a real DNS server.
func TestMain(m *testing.M) {
	net.DefaultResolver = testutil.Resolver(nil)
	os.Exit(m.Run())
}

var (
	owner   = authz.Principal{UserID: testutil.User1.ID, OrgID: testutil.User1.OrganizationID, Role: authz.RoleOwner, Kind: authz.KindUser}
	foreign = authz.Principal{UserID: testutil.User2.ID, OrgID: testutil.User2.OrganizationID, Role: authz.RoleOwner, Kind: authz.KindUser}
)

// testKeys are keys with a clock that the test sets and one private key for all certificates.
type testKeys struct {
	*Keys
	pool  *pgxpool.Pool
	clock time.Time
}

func newTestKeys(t *testing.T) *testKeys {
	t.Helper()

	k := &testKeys{pool: testutil.NewTestDB(t), clock: time.Now()}
	k.Keys = NewKeys(k.pool, func() time.Time { return k.clock })
	k.newPrivate = func() (*rsa.PrivateKey, error) { return testutil.RSAKey(), nil }
	return k
}

func (k *testKeys) generated(t *testing.T) *KeyInfo {
	t.Helper()

	info, err := k.Generate(t.Context(), owner)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	return info
}

// active returns the fingerprint of the key that seals for User1.
func (k *testKeys) active(t *testing.T) string {
	t.Helper()

	key, err := k.Active(t.Context(), owner.OrgID)
	if err != nil {
		t.Fatalf("active key: %v", err)
	}
	return key.Fingerprint
}

// count returns the number of all keys of User1 and of the active ones.
func (k *testKeys) count(t *testing.T) (all, active int) {
	t.Helper()

	err := k.pool.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE active) FROM signing_key WHERE organization_id = $1`,
		owner.OrgID).Scan(&all, &active)
	if err != nil {
		t.Fatalf("count keys: %v", err)
	}
	return all, active
}

// wantRefusal expects the status and the code that a client gets for the error.
func wantRefusal(t *testing.T, step string, err error, status int, code string) {
	t.Helper()

	fiberErr, ok := errors.AsType[*fiber.Error](err)
	if !ok || fiberErr.Code != status || !errors.Is(err, refusals[code]) {
		t.Errorf("%s: %v, want %d %s", step, err, status, code)
	}
}

var refusals = map[string]error{
	webutil.CodeNotFound:          errKeyNotFound,
	webutil.CodeSigningKeyExpired: ErrKeyExpired,
	webutil.CodeKeyFileInvalid:    errKeyFile,
	webutil.CodeKeyPasswordWrong:  errKeyPassword,
	webutil.CodeKeyMissing:        errKeyMissing,
	webutil.CodeKeyTooWeak:        errKeyWeak,
	webutil.CodeCertExpired:       errCertExpired,
	webutil.CodeCertNotYetValid:   errCertNotYet,
	webutil.CodeCertNotForSigning: errCertNotForSign,
}
