package queries

import (
	"fmt"
	"sync"
	"testing"

	"github.com/shurco/gosign/internal/testutil"
)

// Changes of different fields at the same time do not undo each other.
func TestPatchGlobalSetting_Concurrent(t *testing.T) {
	q := NewSettingQueries(testutil.NewTestDB(t))
	const changes = 20

	var wg sync.WaitGroup
	for i := range changes {
		wg.Go(func() {
			if _, err := q.PatchGlobalSetting(t.Context(), "new", map[string]any{fmt.Sprint(i): i}, "test"); err != nil {
				t.Errorf("patch %d: %v", i, err)
			}
		})
	}
	wg.Wait()

	if value, err := q.GetGlobalSetting(t.Context(), "new"); err != nil || len(value) != changes {
		t.Errorf("setting = %v, %v, want %d fields", value, err, changes)
	}
}
