package api

import (
	"strconv"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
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
	userID := authz.From(c).UserID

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
	templates, err := h.templateQueries.GetUserFavoriteTemplates(c.Context(), userID, limit, offset)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get user favorites")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get favorites", nil)
	}

	result := map[string]any{
		"templates": templates,
		"total":     len(templates), // Note: This is approximate since we don't count total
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
// @Failure 409 {object} map[string]any
// @Router /v1/templates/favorites [post]
func (h *TemplateHandler) AddToFavorites(c fiber.Ctx) error {
	userID := authz.From(c).UserID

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
	err := h.templateQueries.AddTemplateFavorite(c.Context(), req.TemplateID, userID)
	if err != nil {
		log.Error().Err(err).Str("template_id", req.TemplateID).Str("user_id", userID).Msg("Failed to add to favorites")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to add to favorites", nil)
	}

	return webutil.Response(c, fiber.StatusCreated, "Added to favorites", map[string]string{
		"template_id": req.TemplateID,
		"user_id":     userID,
	})
}

// RemoveFromFavorites removes template from user's favorites
// @Summary Remove from favorites
// @Description Remove template from user's favorites
// @Tags templates
// @Param template_id path string true "Template ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/templates/favorites/{template_id} [delete]
func (h *TemplateHandler) RemoveFromFavorites(c fiber.Ctx) error {
	userID := authz.From(c).UserID

	templateID := c.Params("template_id")
	if templateID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "template_id is required", nil)
	}

	// Remove from favorites
	err := h.templateQueries.RemoveTemplateFavorite(c.Context(), templateID, userID)
	if err != nil {
		log.Error().Err(err).Str("template_id", templateID).Str("user_id", userID).Msg("Failed to remove from favorites")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to remove from favorites", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Removed from favorites", map[string]string{
		"template_id": templateID,
		"user_id":     userID,
	})
}
