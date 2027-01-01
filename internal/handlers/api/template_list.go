package api

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// List returns a part of the templates of the organization
// @Summary List templates
// @Description Returns the templates of the organization that match every filter, the last changed first. next_cursor is empty at the end of the list. A cursor belongs to the sort_by and sort_order it was made with. A template that changes between two requests can move to another part of a list that is sorted by updated_at.
// @Tags Templates
// @Produce json
// @Param query query string false "Part of the name"
// @Param category query string false "Category"
// @Param tags query string false "Tags the template must have, comma-separated"
// @Param favorites query bool false "Only favorites of the user. An API key has none and gets 400"
// @Param limit query int false "Number of templates, at most 100" default(20)
// @Param cursor query string false "next_cursor of the answer before"
// @Param sort_by query string false "name, created_at or updated_at" default(updated_at)
// @Param sort_order query string false "asc or desc" default(desc)
// @Success 200 {object} webutil.List[models.Template]
// @Failure 400 {object} map[string]any
// @Router /v1/templates [get]
func (h *TemplateHandler) List(c fiber.Ctx) error {
	principal := authz.From(c)

	req := queries.TemplateSearchRequest{
		Query:     c.Query("query"),
		Category:  c.Query("category"),
		Favorites: c.Query("favorites") == "true",
		UserID:    principal.UserID,
		Limit:     limitParam(c, 20),
		Cursor:    c.Query("cursor"),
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

	templates, next, err := h.templateQueries.SearchTemplates(c.Context(), principal.OrgID, req)
	if errors.Is(err, queries.ErrCursor) {
		return errCursor
	}
	if err != nil {
		return queryFailure(c, err, "Template not found", "Failed to retrieve templates")
	}

	return webutil.Response(c, fiber.StatusOK, "templates", webutil.NewList(templates, next))
}
