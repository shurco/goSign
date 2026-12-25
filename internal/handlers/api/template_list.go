package api

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// List returns a part of the templates of the organization
// @Summary List templates
// @Description Returns the templates of the organization that match every filter, the last changed first. The answer has the limit that was used and the total, so a client can load the rest with offset.
// @Tags templates
// @Produce json
// @Param query query string false "Part of the name"
// @Param category query string false "Category"
// @Param tags query string false "Tags the template must have, comma-separated"
// @Param favorites query bool false "Only favorites of the user. An API key has none and gets 400"
// @Param limit query int false "Number of templates, at most 100" default(20)
// @Param offset query int false "Number of templates to skip" default(0)
// @Param sort_by query string false "name, created_at or updated_at" default(updated_at)
// @Param sort_order query string false "asc or desc" default(desc)
// @Success 200 {object} queries.TemplateSearchResult
// @Failure 400 {object} map[string]any
// @Router /v1/templates [get]
func (h *TemplateHandler) List(c fiber.Ctx) error {
	principal := authz.From(c)

	req := queries.TemplateSearchRequest{
		Query:     c.Query("query"),
		Category:  c.Query("category"),
		Favorites: c.Query("favorites") == "true",
		UserID:    principal.UserID,
		Limit:     fiber.Query[int](c, "limit"),
		Offset:    fiber.Query[int](c, "offset"),
		SortBy:    c.Query("sort_by"),
		SortOrder: c.Query("sort_order"),
	}
	for tag := range strings.SplitSeq(c.Query("tags"), ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			req.Tags = append(req.Tags, tag)
		}
	}
	if req.Favorites && principal.UserID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "An API key has no favorites", nil)
	}

	result, err := h.templateQueries.SearchTemplates(c.Context(), principal.OrgID, req)
	if err != nil {
		return queryFailure(c, err, "Template not found", "Failed to retrieve templates")
	}

	return webutil.Response(c, fiber.StatusOK, "templates", result)
}
