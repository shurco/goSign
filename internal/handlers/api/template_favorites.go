package api

import (
	"strconv"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// GetUserFavorites returns user's favorite templates
// @Summary Get user favorites
// @Description Get user's favorite templates with pagination
// @Tags templates
// @Produce json
// @Param limit query int false "Limit (default 20, max 100)"
// @Param offset query int false "Offset for pagination"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/templates/favorites [get]
func (h *TemplateHandler) GetUserFavorites(c fiber.Ctx) error {
	principal := authz.From(c)

	// Parse pagination
	limit, err := strconv.Atoi(c.Query("limit", "20"))
	if err != nil || limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	offset, err := strconv.Atoi(c.Query("offset", "0"))
	if err != nil || offset < 0 {
		offset = 0
	}

	// Get favorites
	found, err := h.templateQueries.SearchTemplates(c.Context(), principal.OrgID, queries.TemplateSearchRequest{
		UserID: principal.UserID, Favorites: true, Limit: limit, Offset: offset,
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to get user favorites")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get favorites", nil)
	}

	result := map[string]any{
		"templates": found.Templates,
		"total":     found.Total,
		"limit":     limit,
		"offset":    offset,
	}

	return webutil.Response(c, fiber.StatusOK, "favorites", result)
}

// AddToFavorites adds template to user's favorites
// @Summary Add to favorites
// @Description Add template to user's favorites
// @Tags templates
// @Accept json
// @Produce json
// @Param template_id body string true "Template ID"
// @Success 201 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/templates/favorites [post]
func (h *TemplateHandler) AddToFavorites(c fiber.Ctx) error {
	principal := authz.From(c)

	// Parse request body
	var req struct {
		TemplateID string `json:"template_id" validate:"required"`
	}
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if req.TemplateID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "template_id is required", nil)
	}

	// Add to favorites
	err := h.templateQueries.AddTemplateFavorite(c.Context(), principal.OrgID, req.TemplateID, principal.UserID)
	if err != nil {
		return templateFailure(c, err, "Template not found", "Failed to add to favorites")
	}

	return webutil.Response(c, fiber.StatusCreated, "Added to favorites", map[string]string{
		"template_id": req.TemplateID,
		"user_id":     principal.UserID,
	})
}

// RemoveFromFavorites removes template from user's favorites
// @Summary Remove from favorites
// @Description Remove template from user's favorites
// @Tags templates
// @Param template_id path string true "Template ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/templates/favorites/{template_id} [delete]
func (h *TemplateHandler) RemoveFromFavorites(c fiber.Ctx) error {
	principal := authz.From(c)

	templateID, err := webutil.UUIDParam(c, "template_id")
	if err != nil {
		return err
	}

	// Remove from favorites
	err = h.templateQueries.RemoveTemplateFavorite(c.Context(), principal.OrgID, templateID, principal.UserID)
	if err != nil {
		return templateFailure(c, err, "Template not found", "Failed to remove from favorites")
	}

	return webutil.Response(c, fiber.StatusOK, "Removed from favorites", map[string]string{
		"template_id": templateID,
		"user_id":     principal.UserID,
	})
}
