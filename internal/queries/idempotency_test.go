package queries

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/shurco/firmisto/internal/testutil"
)

// An attempt that has outlived its lease ends nothing and stores nothing for the one that took over.
func TestIdempotency_TakenOver(t *testing.T) {
	q := NewIdempotencyQueries(testutil.NewTestDB(t))
	org, hash := testutil.User1.OrganizationID, []byte("hash")
	claim := func(lease time.Duration) (IdempotentRequest, bool) {
		t.Helper()
		r, claimed, err := q.Claim(t.Context(), org, "key", hash, uuid.NewString(), lease)
		if err != nil {
			t.Fatalf("claim: %v", err)
		}
		return r, claimed
	}
	first, _ := claim(0)
	second, claimed := claim(time.Minute)
	if !claimed || second.ResourceID != first.ResourceID {
		t.Fatalf("takeover: claimed %t with %s, want the resource %s", claimed, second.ResourceID, first.ResourceID)
	}

	if err := q.Release(t.Context(), org, "key", first.LockedUntil); err != nil {
		t.Fatal(err)
	}
	if err := q.Save(t.Context(), org, "key", first.LockedUntil, 422, []byte("old")); err != nil {
		t.Fatal(err)
	}
	if got, claimed := claim(time.Minute); claimed || got.Done {
		t.Fatalf("after the old attempt: claimed %t, done %t, want a running request", claimed, got.Done)
	}

	if err := q.Save(t.Context(), org, "key", second.LockedUntil, 201, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if got, _ := claim(time.Minute); !got.Done || got.Status != 201 || string(got.Response) != "new" {
		t.Errorf("stored answer = %t %d %q, want 201 new", got.Done, got.Status, got.Response)
	}
}
