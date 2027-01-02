package api

import (
	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// StatsHandler handles statistics requests
type StatsHandler struct {
	documents *queries.DocumentQueries
}

// NewStatsHandler creates new stats handler
func NewStatsHandler(documents *queries.DocumentQueries) *StatsHandler {
	return &StatsHandler{documents: documents}
}

// Get returns dashboard statistics
// @Summary Get dashboard statistics
// @Description Returns the numbers of the organization: documents by status, templates and signers. Drafts are not counted. total_submissions also has the documents that were declined, expired or voided.
// @Tags stats
// @Produce json
// @Success 200 {object} queries.DocumentStats
// @Router /v1/stats [get]
func (h *StatsHandler) Get(c fiber.Ctx) error {
	stats, err := h.documents.Stats(c.Context(), authz.From(c).OrgID)
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "Stats retrieved", stats)
}

// RegisterRoutes registers stats routes
func (h *StatsHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/", authz.Require(authz.DocumentRead), h.Get)
}
