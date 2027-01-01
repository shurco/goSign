package queries

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/testutil"
)

// ReturnJob takes the attempt back, so the next owner has the same attempt number. A repeated
// ReturnJob of the first owner, who did not get the answer, must not take the job from the second.
func TestReturnJob_Repeated(t *testing.T) {
	q := NewJobQueries(testutil.NewTestDB(t))
	now := time.Now()
	if err := q.AddJob(t.Context(), "test", []byte(`{}`), "", 0, now); err != nil {
		t.Fatalf("add: %v", err)
	}
	claim := func(now time.Time) Job {
		t.Helper()
		job, err := q.ClaimJob(t.Context(), []string{"test"}, 7, now, now.Add(time.Minute))
		if err != nil {
			t.Fatalf("claim: %v", err)
		}
		return job
	}

	first := claim(now)
	if err := q.ReturnJob(t.Context(), first); err != nil {
		t.Fatalf("return: %v", err)
	}
	second := claim(now.Add(time.Second))
	if first.Attempt != second.Attempt {
		t.Fatalf("attempts %d and %d, want the same", first.Attempt, second.Attempt)
	}
	if err := q.ReturnJob(t.Context(), first); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("repeated return: %v, want pgx.ErrNoRows", err)
	}
	if err := q.FinishJob(t.Context(), second, now); err != nil {
		t.Errorf("finish of the second owner: %v", err)
	}
}
