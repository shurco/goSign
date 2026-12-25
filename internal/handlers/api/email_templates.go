package api

import (
	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// EmailTemplateHandler handles email template API requests
type EmailTemplateHandler struct {
	emailTemplateQueries *queries.EmailTemplateQueries
}

const emailTemplateNotFound = "Email template not found"

// NewEmailTemplateHandler creates a new email template handler
func NewEmailTemplateHandler(emailTemplateQueries *queries.EmailTemplateQueries) *EmailTemplateHandler {
	return &EmailTemplateHandler{
		emailTemplateQueries: emailTemplateQueries,
	}
}

// GetAllEmailTemplates retrieves all email templates for the current organization
// @Summary Get all email templates
// @Description Returns all email templates for the current organization (and system templates)
// @Tags email-templates
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/settings/email/templates [get]
func (h *EmailTemplateHandler) GetAllEmailTemplates(c fiber.Ctx) error {
	locale := c.Query("locale", "en")
	var localePtr *string
	if locale != "" {
		localePtr = &locale
	}

	templates, err := h.emailTemplateQueries.GetAllEmailTemplates(c.Context(), authz.From(c).OrgID, localePtr)
	if err != nil {
		return queryFailure(c, err, emailTemplateNotFound, "Failed to get email templates")
	}

	log.Info().Int("count", len(templates)).Msg("Retrieved email templates")

	return webutil.Response(c, fiber.StatusOK, "Email templates retrieved successfully", map[string]any{
		"templates": templates,
	})
}

// GetEmailTemplate retrieves a specific email template by name
// @Summary Get email template
// @Description Returns a specific email template by name for current organization
// @Tags email-templates
// @Produce json
// @Param name path string true "Template name"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/settings/email/templates/{name} [get]
func (h *EmailTemplateHandler) GetEmailTemplate(c fiber.Ctx) error {
	templateName := c.Params("name")
	if templateName == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "Template name is required", nil)
	}

	locale := c.Query("locale", "en")
	template, err := h.emailTemplateQueries.GetEmailTemplate(c.Context(), authz.From(c).OrgID, templateName, locale)
	if err != nil {
		return queryFailure(c, err, emailTemplateNotFound, "Failed to get email template")
	}

	return webutil.Response(c, fiber.StatusOK, "Email template retrieved successfully", map[string]any{
		"template": template,
	})
}

// CreateEmailTemplate creates a new email template for the current organization
// @Summary Create email template
// @Description Creates a new email template for the current organization
// @Tags email-templates
// @Accept json
// @Produce json
// @Param body body models.EmailTemplateRequest true "Email template data"
// @Success 201 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/settings/email/templates [post]
func (h *EmailTemplateHandler) CreateEmailTemplate(c fiber.Ctx) error {
	orgID := authz.From(c).OrgID

	var req models.EmailTemplateRequest
	if err := c.Bind().JSON(&req); err != nil {
		log.Error().Err(err).Msg("Failed to parse email template request")
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if req.Name == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "Template name is required", nil)
	}

	if req.Locale == "" {
		req.Locale = "en"
	}

	if req.Content == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "Template content is required", nil)
	}

	existing, err := h.emailTemplateQueries.GetEmailTemplate(c.Context(), orgID, req.Name, req.Locale)
	if err == nil && existing != nil {
		return webutil.Response(c, fiber.StatusConflict, "Template with this name and locale already exists", nil)
	}

	template := &models.EmailTemplate{
		Name:    req.Name,
		Locale:  req.Locale,
		Subject: req.Subject,
		Content: req.Content,
	}

	if err := h.emailTemplateQueries.CreateEmailTemplate(c.Context(), orgID, template); err != nil {
		return queryFailure(c, err, emailTemplateNotFound, "Failed to create email template")
	}

	return webutil.Response(c, fiber.StatusCreated, "Email template created successfully", map[string]any{
		"template": template,
	})
}

// UpdateEmailTemplate updates an existing email template
// @Summary Update email template
// @Description Updates an existing email template (non-system templates only)
// @Tags email-templates
// @Accept json
// @Produce json
// @Param id path string true "Template ID"
// @Param body body models.EmailTemplateRequest true "Email template data"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/settings/email/templates/{id} [put]
func (h *EmailTemplateHandler) UpdateEmailTemplate(c fiber.Ctx) error {
	templateID := c.Params("id")
	if templateID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "Template ID is required", nil)
	}

	var req models.EmailTemplateRequest
	if err := c.Bind().JSON(&req); err != nil {
		log.Error().Err(err).Msg("Failed to parse email template request")
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	// Validate input
	if req.Locale == "" {
		req.Locale = "en" // Default to English
	}
	if req.Content == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "Template content is required", nil)
	}

	orgID := authz.From(c).OrgID
	existing, err := h.emailTemplateQueries.GetEmailTemplateByID(c.Context(), orgID, templateID)
	if err != nil {
		return queryFailure(c, err, emailTemplateNotFound, "Failed to get email template")
	}

	if existing.OrganizationID == nil {
		return webutil.Response(c, fiber.StatusForbidden, "Cannot update system templates", nil)
	}

	// Prevent changing template name - use existing name from database
	// Changing the name could break email sending functionality
	// If name is provided in request, it must match existing name
	if req.Name != "" && req.Name != existing.Name {
		return webutil.Response(c, fiber.StatusBadRequest, "Cannot change template name", nil)
	}

	// Update template (always use existing name and locale, ignore from request)
	template := &models.EmailTemplate{
		Name:    existing.Name,   // Always use existing name to prevent breaking email sending
		Locale:  existing.Locale, // Always use existing locale
		Subject: req.Subject,
		Content: req.Content,
	}

	if err := h.emailTemplateQueries.UpdateEmailTemplate(c.Context(), orgID, templateID, template); err != nil {
		return queryFailure(c, err, emailTemplateNotFound, "Failed to update email template")
	}

	// Get updated template
	updated, err := h.emailTemplateQueries.GetEmailTemplateByID(c.Context(), orgID, templateID)
	if err != nil {
		return queryFailure(c, err, emailTemplateNotFound, "Failed to get updated template")
	}

	return webutil.Response(c, fiber.StatusOK, "Email template updated successfully", map[string]any{
		"template": updated,
	})
}

// DeleteEmailTemplate deletes an email template
// @Summary Delete email template
// @Description Deletes an email template (non-system templates only)
// @Tags email-templates
// @Produce json
// @Param id path string true "Template ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/settings/email/templates/{id} [delete]
func (h *EmailTemplateHandler) DeleteEmailTemplate(c fiber.Ctx) error {
	templateID := c.Params("id")
	if templateID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "Template ID is required", nil)
	}

	orgID := authz.From(c).OrgID
	existing, err := h.emailTemplateQueries.GetEmailTemplateByID(c.Context(), orgID, templateID)
	if err != nil {
		return queryFailure(c, err, emailTemplateNotFound, "Failed to get email template")
	}

	if existing.OrganizationID == nil {
		return webutil.Response(c, fiber.StatusForbidden, "Cannot delete system templates", nil)
	}

	if err := h.emailTemplateQueries.DeleteEmailTemplate(c.Context(), orgID, templateID); err != nil {
		return queryFailure(c, err, emailTemplateNotFound, "Failed to delete email template")
	}

	return webutil.Response(c, fiber.StatusOK, "Email template deleted successfully", nil)
}

// RegisterRoutes registers email template routes
func (h *EmailTemplateHandler) RegisterRoutes(router fiber.Router) {
	manage := authz.Require(authz.MailTemplateManage)
	router.Get("/", manage, h.GetAllEmailTemplates)
	router.Get("/:name", manage, h.GetEmailTemplate)
	router.Post("/", manage, h.CreateEmailTemplate)
	router.Put("/:id", manage, h.UpdateEmailTemplate)
	router.Delete("/:id", manage, h.DeleteEmailTemplate)
}
