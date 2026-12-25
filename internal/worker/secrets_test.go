package worker

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

// The worker stops before it can write anything with the wrong key.
func TestSecrets_WrongKeyAtStart(t *testing.T) {
	pool := testutil.NewTestDB(t)
	prev := queries.DB
	t.Cleanup(func() {
		queries.DB = prev
		testutil.UseSecretKey(t) // Run sets the key of the environment
	})
	if err := queries.CheckSecretKey(t.Context(), pool); err != nil {
		t.Fatalf("first start: %v", err)
	}
	testutil.SetServerEnv(t, pool)
	t.Setenv("GOSIGN_DATA_DIR", t.TempDir())
	t.Setenv("GOSIGN_WORKER_GRPC_ADDR", "no address") // a worker that takes the wrong key stops here
	t.Setenv("GOSIGN_SECRET_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("w", 32))))

	if err := Run(); err == nil || !strings.Contains(err.Error(), "GOSIGN_SECRET_KEY") {
		t.Errorf("Run() = %v, want an error that names GOSIGN_SECRET_KEY", err)
	}
}
