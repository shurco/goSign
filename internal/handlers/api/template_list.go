package api

import (
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// List returns a page of the templates of the organization
// @Summary List templates
// @Description Returns the templates of the organization, the last changed first
// @Tags templates
// @Produce json
// @Param query query string false "Search query"
// @Param page query int false "Page number" default(1)
// @Param page_size query int false "Page size" default(20)
// @Success 200 {object} map[string]any
// @Router /v1/templates [get]
func (h *TemplateHandler) List(c fiber.Ctx) error {
	principal := authz.From(c)
	page, pageSize := pageParams(c)

	result, err := h.templateQueries.SearchTemplates(c.Context(), principal.OrgID, queries.TemplateSearchRequest{
		Query:  c.Query("query"),
		UserID: principal.UserID,
		Limit:  pageSize,
		Offset: (page - 1) * pageSize,
	})
	if err != nil {
		return queryFailure(c, err, "Template not found", "Failed to retrieve templates")
	}

	return webutil.Response(c, fiber.StatusOK, "template", pageOf(result.Templates, result.Total, page, pageSize))
}

// SearchTemplates searches templates with filters
// @Summary Search templates
// @Description Search templates with filters, pagination and sorting
// @Tags templates
// @Accept json
// @Produce json
// @Param query query string false "Search query"
// @Param category query string false "Category filter"
// @Param tags query []string false "Tags filter (comma-separated)"
// @Param favorites query bool false "Show only favorites"
// @Param limit query int false "Limit (default 20, max 100)"
// @Param offset query int false "Offset for pagination"
// @Param sort_by query string false "Sort by field (name, created_at, updated_at)"
// @Param sort_order query string false "Sort order (asc, desc)"
// @Success 200 {object} queries.TemplateSearchResult
// @Failure 400 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/templates/search [get]
func (h *TemplateHandler) SearchTemplates(c fiber.Ctx) error {
	principal := authz.From(c)

	// Parse query parameters
	req := queries.TemplateSearchRequest{
		Query:     c.Query("query"),
		Category:  c.Query("category"),
		UserID:    principal.UserID,
		SortBy:    c.Query("sort_by"),
		SortOrder: c.Query("sort_order"),
	}

	// Parse tags (comma-separated)
	if tagsStr := c.Query("tags"); tagsStr != "" {
		req.Tags = strings.Split(tagsStr, ",")
		for i, tag := range req.Tags {
			req.Tags[i] = strings.TrimSpace(tag)
		}
	}

	// Parse favorites flag
	if favoritesStr := c.Query("favorites"); favoritesStr != "" {
		req.Favorites = favoritesStr == "true"
	}
	if req.Favorites && principal.UserID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "An API key has no favorites", nil)
	}

	// Parse pagination
	limit, err := strconv.Atoi(c.Query("limit", "20"))
	if err != nil || limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	req.Limit = limit

	offset, err := strconv.Atoi(c.Query("offset", "0"))
	if err != nil || offset < 0 {
		offset = 0
	}
	req.Offset = offset

	// Search templates
	result, err := h.templateQueries.SearchTemplates(c.Context(), principal.OrgID, req)
	if err != nil {
		log.Error().Err(err).Msg("Failed to search templates")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to search templates", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "templates", result)
}
