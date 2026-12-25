package handlers

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/queries"
	workerv1 "github.com/shurco/gosign/internal/rpc/workerv1"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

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

// jobsStatus returns nil if the database does not answer.
func (h *HealthHandler) jobsStatus(ctx context.Context) any {
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	stats, err := h.jobs.JobStats(ctx, time.Now())
	if err != nil {
		logging.Log.Err(err).Msg("Failed to read the state of the job queue")
		return nil
	}
	return fiber.Map{"oldest_overdue_seconds": int(stats.OldestOverdue.Seconds()), "dead": stats.Dead}
}
