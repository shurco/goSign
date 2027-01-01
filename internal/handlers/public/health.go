package handlers

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/queries"
	workerv1 "github.com/shurco/firmisto/internal/rpc/workerv1"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// delayed is how long a job may wait before the queue counts as delayed.
const delayed = time.Minute

// statusTimeout keeps /health fast even when the worker or the database is unreachable.
const statusTimeout = 500 * time.Millisecond

// HealthHandler reports API liveness and, best-effort, worker status via gRPC and the job queue.
type HealthHandler struct {
	worker workerv1.WorkerServiceClient
	jobs   *queries.JobQueries
}

// NewHealthHandler creates a health handler; worker may be nil (no client).
func NewHealthHandler(worker workerv1.WorkerServiceClient, jobs *queries.JobQueries) *HealthHandler {
	return &HealthHandler{worker: worker, jobs: jobs}
}

// Health responds 200 while the API is alive; a worker outage or stuck jobs do not fail it.
func (h *HealthHandler) Health(c fiber.Ctx) error {
	return webutil.Response(c, fiber.StatusOK, "Pong", fiber.Map{
		"worker": h.workerStatus(c.Context()),
		"jobs":   h.jobsStatus(c.Context()),
	})
}

func (h *HealthHandler) workerStatus(ctx context.Context) string {
	if h.worker != nil {
		ctx, cancel := context.WithTimeout(ctx, statusTimeout)
		defer cancel()
		if _, err := h.worker.Status(ctx, &workerv1.StatusRequest{}); err == nil {
			return "ok"
		}
	}
	return "unavailable"
}

// jobsStatus tells only whether the queue keeps up. Everybody can read it, and the number of dead jobs
// would show a stranger that an email to a known address has failed, so that the address has an
// account. The numbers are for the administrator of the server, in /v1/server/jobs.
func (h *HealthHandler) jobsStatus(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	oldest, err := h.jobs.OldestOverdue(ctx, time.Now())
	switch {
	case err != nil:
		logging.Log.Err(err).Msg("Failed to read the state of the job queue")
		return "unavailable"
	case oldest > delayed:
		return "delayed"
	default:
		return "ok"
	}
}
