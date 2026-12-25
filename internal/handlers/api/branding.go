package api

import (
	"encoding/json"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// BrandingHandler handles branding-related API requests
type BrandingHandler struct {
	brandQueries *queries.BrandQueries
}

// NewBrandingHandler creates a new branding handler
func NewBrandingHandler(brandQueries *queries.BrandQueries) *BrandingHandler {
	return &BrandingHandler{
		brandQueries: brandQueries,
	}
}

// GetBranding returns current branding settings
// @Summary Get branding settings
// @Description Returns the branding settings of the organization
// @Tags branding
// @Produce json
// @Success 200 {object} models.BrandingSettings
// @Router /v1/settings/branding [get]
func (h *BrandingHandler) GetBranding(c fiber.Ctx) error {
	if h.brandQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Brand queries not initialized", nil)
	}

	orgID := authz.From(c).OrgID
	branding := models.BrandingSettings{
		ShowPoweredBy: true,
	}

	settings, err := h.brandQueries.GetBrand(c.Context(), orgID)
	if err != nil {
		log.Error().Err(err).Str("organization_id", orgID).Msg("Failed to load branding settings")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to load settings", nil)
	}

	if rawJSON, err := json.Marshal(settings); err == nil {
		// Defaults above are kept for keys absent in the stored settings.
		_ = json.Unmarshal(rawJSON, &branding)
	}

	return webutil.Response(c, fiber.StatusOK, "Branding retrieved successfully", map[string]any{
		"branding": branding,
	})
}

// UpdateBrandingSettingsRequest request body for updating branding
type UpdateBrandingSettingsRequest struct {
	// RawMessage keeps only the keys the client actually sent,
	// so partial updates don't reset the remaining settings.
	Branding json.RawMessage `json:"branding"`
}

// UpdateBranding updates branding settings
// @Summary Update branding settings
// @Description Updates the branding settings of the organization, merging provided keys into stored settings
// @Tags branding
// @Accept json
// @Produce json
// @Param body body models.BrandingSettings true "Branding settings"
// @Success 200 {object} map[string]any
// @Router /v1/settings/branding [put]
func (h *BrandingHandler) UpdateBranding(c fiber.Ctx) error {
	var req UpdateBrandingSettingsRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	var typed models.BrandingSettings
	if err := json.Unmarshal(req.Branding, &typed); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid branding settings", nil)
	}
	var patch map[string]any
	if err := json.Unmarshal(req.Branding, &patch); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid branding settings", nil)
	}

	if h.brandQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Brand queries not initialized", nil)
	}

	orgID := authz.From(c).OrgID
	branding, err := h.brandQueries.PatchBrand(c.Context(), orgID, patch)
	if err != nil {
		log.Error().Err(err).Str("organization_id", orgID).Msg("Failed to save branding settings")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to save settings", nil)
	}

	log.Info().Str("organization_id", orgID).Msg("Branding settings updated")

	return webutil.Response(c, fiber.StatusOK, "Branding updated successfully", map[string]any{
		"branding": branding,
	})
}

// RegisterRoutes registers all branding routes
func (h *BrandingHandler) RegisterRoutes(router fiber.Router) {
	manage := authz.Require(authz.BrandManage)
	router.Get("/", manage, h.GetBranding)
	router.Put("/", manage, h.UpdateBranding)
}
