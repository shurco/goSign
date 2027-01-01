package api

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const jobNotFound = "Job not found"

// JobHandler shows the administrator of the server which jobs of the queue did not run.
type JobHandler struct {
	jobs *queries.JobQueries
}

// NewJobHandler creates a job handler.
func NewJobHandler(jobs *queries.JobQueries) *JobHandler {
	return &JobHandler{jobs: jobs}
}

// List returns the jobs that failed for good, or those that wait too long
// @Summary List jobs
// @Description The jobs (emails, SMS, webhooks, finished PDFs) that failed for good (dead), or that could run and wait (overdue). Without the data of the jobs, which belongs to organizations
// @Tags server
// @Produce json
// @Param status query string false "dead (default) or overdue"
// @Param limit query int false "1 to 100, default 50"
// @Param offset query int false "Default 0"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Router /v1/server/jobs [get]
func (h *JobHandler) List(c fiber.Ctx) error {
	list := c.Query("status", "dead")
	if lists := queries.JobLists(); !slices.Contains(lists, list) {
		return fiber.NewError(fiber.StatusBadRequest, "status must be one of: "+strings.Join(lists, " "))
	}
	limit, offset := fiber.Query(c, "limit", 50), fiber.Query(c, "offset", 0)
	limit, offset = min(max(limit, 1), 100), max(offset, 0)

	jobs, total, err := h.jobs.ListJobs(c.Context(), list, time.Now(), limit, offset)
	if err != nil {
		return queryFailure(c, err, jobNotFound, "Failed to list jobs")
	}
	return webutil.Response(c, fiber.StatusOK, "jobs", map[string]any{
		"items": jobs, "total": total, "limit": limit, "offset": offset,
	})
}

// Retry runs a dead job again
// @Summary Retry a job
// @Description Puts a job that failed for good back into the queue, with all its attempts. 409 job_not_dead if it waits, runs or is done
// @Tags server
// @Produce json
// @Param id path string true "Job ID"
// @Success 200 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Router /v1/server/jobs/{id}/retry [post]
func (h *JobHandler) Retry(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	err = h.jobs.ReviveJob(c.Context(), id, time.Now())
	if errors.Is(err, queries.ErrJobNotDead) {
		return webutil.NewError(fiber.StatusConflict, webutil.CodeJobNotDead, "Only a job that failed for good can be repeated")
	}
	if err != nil {
		return queryFailure(c, err, jobNotFound, "Failed to retry the job")
	}
	return webutil.Response(c, fiber.StatusOK, "job_queued", map[string]string{"id": id})
}

// RegisterRoutes registers the routes of the jobs
func (h *JobHandler) RegisterRoutes(router fiber.Router) {
	admin := authz.Require(authz.ServerManage)
	router.Get("/", admin, h.List)
	router.Post("/:id/retry", admin, h.Retry)
}
