package queries

import (
	"testing"
	"time"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
)

// The column has no time zone: a server east of UTC must not keep a key valid for longer.
func TestAPIKeyCreate_ExpiresAt(t *testing.T) {
	keys := NewAPIKeyRepository(testutil.NewTestDB(t))
	expires := time.Date(2027, time.January, 31, 23, 59, 59, 0, time.FixedZone("CET", 3600))
	key := &models.APIKey{Name: "ci", KeyHash: "hash", Enabled: true, ExpiresAt: &expires}
	if err := keys.Create(t.Context(), testutil.User1.OrganizationID, key); err != nil {
		t.Fatalf("create key: %v", err)
	}

	stored, err := keys.GetByKeyHash(t.Context(), key.KeyHash)
	if err != nil {
		t.Fatalf("read key: %v", err)
	}
	if stored.ExpiresAt == nil || !stored.ExpiresAt.Equal(expires) {
		t.Errorf("expires_at = %v, want %s", stored.ExpiresAt, expires.UTC())
	}
}
