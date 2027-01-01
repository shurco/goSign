package api

import (
	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// AddToFavorites adds template to user's favorites
// @Summary Add to favorites
// @Description Add template to user's favorites
// @Tags Favorites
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
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	// Add to favorites
	err := h.templateQueries.AddTemplateFavorite(c.Context(), principal.OrgID, req.TemplateID, principal.UserID)
	if err != nil {
		return queryFailure(c, err, "Template not found", "Failed to add to favorites")
	}

	return webutil.Response(c, fiber.StatusCreated, "Added to favorites", map[string]string{
		"template_id": req.TemplateID,
		"user_id":     principal.UserID,
	})
}

// RemoveFromFavorites removes template from user's favorites
// @Summary Remove from favorites
// @Description Remove template from user's favorites
// @Tags Favorites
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
		return queryFailure(c, err, "Template not found", "Failed to remove from favorites")
	}

	return webutil.Response(c, fiber.StatusOK, "Removed from favorites", map[string]string{
		"template_id": templateID,
		"user_id":     principal.UserID,
	})
}
