package api

import (
	"context"
	"encoding/base64"
	"strings"
	"unicode"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/brand"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// BrandingHandler handles branding-related API requests
type BrandingHandler struct {
	brandQueries *queries.BrandQueries
	pool         *pgxpool.Pool
	files        *files.Store
}

// NewBrandingHandler creates a new branding handler
func NewBrandingHandler(brandQueries *queries.BrandQueries, pool *pgxpool.Pool, store *files.Store) *BrandingHandler {
	return &BrandingHandler{brandQueries: brandQueries, pool: pool, files: store}
}

// BrandingData is the brand as the page of the settings needs it.
type BrandingData struct {
	Branding         models.BrandSettings `json:"branding"`
	OrganizationName string               `json:"organization_name"` // stands in for an empty name
	LogoFileID       string               `json:"logo_file_id"`
	Logo             string               `json:"logo"` // the picture as a data URL, "" without a logo
}

// GetBranding returns the brand of the organization
// @Summary Get branding settings
// @Description Returns the brand of the organization with its logo
// @Tags branding
// @Produce json
// @Success 200 {object} BrandingData
// @Router /v1/settings/branding [get]
func (h *BrandingHandler) GetBranding(c fiber.Ctx) error {
	return h.respond(c, "Branding retrieved successfully")
}

// UpdateBrandingSettingsRequest request body for updating branding
type UpdateBrandingSettingsRequest struct {
	Branding *models.BrandSettings `json:"branding" validate:"required"`
}

// UpdateBranding replaces the settings of the brand
// @Summary Update branding settings
// @Description Replaces the settings of the brand: a value that is not sent is cleared. The logo has its own route
// @Tags branding
// @Accept json
// @Produce json
// @Param body body UpdateBrandingSettingsRequest true "Branding settings"
// @Success 200 {object} BrandingData
// @Router /v1/settings/branding [put]
func (h *BrandingHandler) UpdateBranding(c fiber.Ctx) error {
	var req UpdateBrandingSettingsRequest
	if err := webutil.BindJSON(c, &req, func() { tidyBrand(req.Branding) }); err != nil {
		return err
	}
	s := *req.Branding
	// A line break in a name or an address would add a header to an email.
	if webutil.UnsafeName(s.Name+s.SenderName) || hasControl(s.ReplyTo, "") || hasControl(s.EmailFooter, "\r\n\t") {
		return fiber.NewError(fiber.StatusBadRequest, "A value of the brand has a character that is not allowed")
	}
	if err := h.brandQueries.SaveBrand(c.Context(), authz.From(c).OrgID, s); err != nil {
		return err
	}
	return h.respond(c, "Branding updated successfully")
}

func tidyBrand(s *models.BrandSettings) {
	if s == nil {
		return
	}
	for _, value := range []*string{&s.Name, &s.Color, &s.SenderName, &s.ReplyTo, &s.EmailFooter} {
		*value = strings.TrimSpace(*value)
	}
	s.Color = strings.ToLower(s.Color)
}

// hasControl tells whether the text has a control character that is not one of allowed.
func hasControl(text, allowed string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && !strings.ContainsRune(allowed, r) })
}

// UploadLogo makes a picture the logo of the organization
// @Summary Upload the logo
// @Description PNG or JPEG of at most 1 MB and 2000 x 2000 pixels. It is stored written anew, at most 400 pixels high
// @Tags branding
// @Accept mpfd
// @Produce json
// @Param file formData file true "PNG or JPEG"
// @Success 200 {object} BrandingData
// @Failure 422 {object} map[string]any "logo_invalid"
// @Router /v1/settings/branding/logo [put]
func (h *BrandingHandler) UploadLogo(c fiber.Ctx) error {
	header, err := c.FormFile("file")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Send the picture as the form field file")
	}
	if header.Size > brand.MaxLogoBytes {
		return logoRefused()
	}
	data, err := readFormFile(header)
	if err != nil {
		return err
	}
	logo, err := brand.Logo(data)
	if err != nil {
		return logoRefused()
	}

	orgID := authz.From(c).OrgID
	file, err := h.files.Put(c.Context(), h.pool, files.In{
		OrgID: orgID, Kind: files.KindBrand, MIME: logo.MIME, Data: logo.Data,
		Width: float64(logo.Width), Height: float64(logo.Height),
	})
	if err != nil {
		return err
	}
	old, err := h.brandQueries.SwapLogo(c.Context(), orgID, file.ID)
	if err != nil {
		h.deleteLogoFile(c.Context(), orgID, file.ID)
		return err
	}
	h.deleteLogoFile(c.Context(), orgID, old)
	return h.respond(c, "Logo saved")
}

// DeleteLogo takes the logo of the organization away
// @Summary Delete the logo
// @Tags branding
// @Produce json
// @Success 200 {object} BrandingData
// @Router /v1/settings/branding/logo [delete]
func (h *BrandingHandler) DeleteLogo(c fiber.Ctx) error {
	orgID := authz.From(c).OrgID
	old, err := h.brandQueries.SwapLogo(c.Context(), orgID, "")
	if err != nil {
		return err
	}
	h.deleteLogoFile(c.Context(), orgID, old)
	return h.respond(c, "Logo deleted")
}

func logoRefused() error {
	return webutil.NewError(fiber.StatusUnprocessableEntity, webutil.CodeLogoInvalid, brand.ErrLogo.Error())
}

// deleteLogoFile deletes a file that is the logo no more. A failure only leaves an unused file.
func (h *BrandingHandler) deleteLogoFile(ctx context.Context, orgID, id string) {
	if id == "" {
		return
	}
	ctx = context.WithoutCancel(ctx)
	// ponytail: a file that is kept here stays after the document has its own, add a sweep if they pile up
	awaited, err := h.brandQueries.LogoAwaited(ctx, orgID, id)
	if awaited {
		return
	}
	if err == nil {
		err = h.files.Delete(ctx, orgID, id)
	}
	if err != nil {
		log.Warn().Err(err).Str("organization_id", orgID).Str("file_id", id).Msg("Failed to delete the old logo")
	}
}

// respond answers with the brand of the organization of the sender.
func (h *BrandingHandler) respond(c fiber.Ctx, message string) error {
	orgID := authz.From(c).OrgID
	stored, err := h.brandQueries.GetBrand(c.Context(), orgID)
	if err != nil {
		return err
	}
	data := BrandingData{Branding: stored.BrandSettings, OrganizationName: stored.OrganizationName, LogoFileID: stored.LogoFileID}
	if stored.LogoFileID != "" {
		// Without its bytes the rest of the brand can still be changed, and the logo replaced.
		if picture, file, err := h.files.Open(c.Context(), orgID, stored.LogoFileID); err != nil {
			log.Warn().Err(err).Str("organization_id", orgID).Msg("Failed to read the logo")
		} else {
			data.Logo = "data:" + file.MIME + ";base64," + base64.StdEncoding.EncodeToString(picture)
		}
	}
	return webutil.Response(c, fiber.StatusOK, message, data)
}

// RegisterRoutes registers all branding routes
func (h *BrandingHandler) RegisterRoutes(router fiber.Router) {
	manage := authz.Require(authz.BrandManage)
	router.Get("/", manage, h.GetBranding)
	router.Put("/", manage, h.UpdateBranding)
	router.Put("/logo", manage, h.UploadLogo)
	router.Delete("/logo", manage, h.DeleteLogo)
}
