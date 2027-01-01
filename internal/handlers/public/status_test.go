package handlers

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/shurco/firmisto/internal/queries"
	workerv1 "github.com/shurco/firmisto/internal/rpc/workerv1"
	"github.com/shurco/firmisto/internal/testutil"
)

// aliveWorker answers when it is asked for its status; it has no other method.
type aliveWorker struct{ workerv1.WorkerServiceClient }

func (aliveWorker) Status(context.Context, *workerv1.StatusRequest, ...grpc.CallOption) (*workerv1.StatusResponse, error) {
	return &workerv1.StatusResponse{}, nil
}

// A worker that answers and takes no job is no use either.
func TestStatus_WorkerDelayed(t *testing.T) {
	pool := testutil.NewTestDB(t)
	status := &StatusHandler{health: NewHealthHandler(aliveWorker{}, queries.NewJobQueries(pool))}
	worker := func() (got check) {
		for range 20 { // the queue is read within half a second, and other tests keep the database busy
			if got = status.checkWorker(t.Context()); got.Code != "queue_unreadable" {
				break
			}
		}
		return got
	}

	if got := worker(); got != passed {
		t.Errorf("an empty queue: %+v, want ok", got)
	}
	_, err := pool.Exec(t.Context(), `INSERT INTO job (kind, payload, run_at) VALUES ('test', '{}', $1)`, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatalf("add a job: %v", err)
	}
	if got := worker(); got != (check{Status: checkWarning, Code: "delayed"}) {
		t.Errorf("a job that waits for an hour: %+v, want a warning", got)
	}
}
