package api

import (
	"cmp"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/files"
	"github.com/shurco/gosign/internal/idempotency"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/pdfimport"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services/field"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// TemplateHandler handles requests to templates
type TemplateHandler struct {
	templateQueries *queries.TemplateQueries
	importer        *pdfimport.Importer
	store           *files.Store
}

// NewTemplateHandler creates new handler
func NewTemplateHandler(templateQueries *queries.TemplateQueries, importer *pdfimport.Importer, store *files.Store) *TemplateHandler {
	return &TemplateHandler{templateQueries: templateQueries, importer: importer, store: store}
}

// Get returns a template of the organization
// @Summary Get template by ID
// @Tags Templates
// @Produce json
// @Param id path string true "Template ID"
// @Success 200 {object} answeredTemplate "content and revision"
// @Failure 404 {object} map[string]any
// @Router /v1/templates/{id} [get]
func (h *TemplateHandler) Get(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}

	return h.answer(c, fiber.StatusOK, id, nil)
}

// answeredTemplate is a template with the warnings about the file that was just imported.
type answeredTemplate struct {
	*queries.StoredTemplate
	Warnings []string `json:"warnings,omitempty"` // links_removed, fonts_not_embedded
}

// answer answers with the stored template and ready addresses of the pictures of its pages.
func (h *TemplateHandler) answer(c fiber.Ctx, status int, id string, warnings []string) error {
	template, err := h.templateQueries.Template(c.Context(), authz.From(c).OrgID, id)
	if err != nil {
		return queryFailure(c, err, "Template not found", "Failed to retrieve template")
	}
	h.store.Address(template.Documents)
	return webutil.Response(c, status, "template", answeredTemplate{template, warnings})
}

// CreateTemplateRequest request body for creating empty template
type CreateTemplateRequest struct {
	Name     string  `json:"name" validate:"required,max=255"`
	Category *string `json:"category,omitempty" validate:"omitempty,max=100"`
}

// Create creates an empty template
// @Summary Create template
// @Description Creates a template without pages. Pages come from /v1/templates/{id}/pages or /v1/templates/{id}/from-file
// @Tags Templates
// @Accept json
// @Produce json
// @Param body body CreateTemplateRequest true "Create template request"
// @Success 201 {object} answeredTemplate
// @Failure 400 {object} map[string]any
// @Router /v1/templates [post]
func (h *TemplateHandler) Create(c fiber.Ctx) error {
	var req CreateTemplateRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	// Create empty template with all required fields
	template := &models.Template{
		ID:        cmp.Or(idempotency.ResourceID(c), uuid.New().String()),
		Slug:      uuid.New().String(),
		Name:      req.Name,
		Source:    "web",                      // Required field - source of template creation
		Settings:  &models.TemplateSettings{}, // Required field - initialize with default settings
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// Set category if provided
	if req.Category != nil && *req.Category != "" {
		template.Category = *req.Category
	}

	content := docform.Form{Version: docform.Version}
	if err := h.templateQueries.CreateTemplate(c.Context(), authz.From(c).OrgID, template, content); err != nil {
		log.Error().Err(err).Msg("Failed to create empty template")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to create template", nil)
	}

	return h.answer(c, fiber.StatusCreated, template.ID, nil)
}

// CopyTemplateRequest request body for copying a template
type CopyTemplateRequest struct {
	Name string `json:"name" validate:"required,max=255"`
}

// Copy makes a copy of a template
// @Summary Copy template
// @Description Makes a copy in the same folder. Both templates show the same pages, which never change: a change of one template does not touch the other. It is not a favorite.
// @Tags Templates
// @Accept json
// @Produce json
// @Param id path string true "Template ID"
// @Param body body CopyTemplateRequest true "Name of the copy"
// @Success 201 {object} answeredTemplate
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/templates/{id}/copy [post]
func (h *TemplateHandler) Copy(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var req CopyTemplateRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	copied, err := h.templateQueries.CopyTemplate(c.Context(), authz.From(c).OrgID, id, req.Name)
	if err != nil {
		return queryFailure(c, err, "Template not found", "Failed to copy template")
	}

	return h.answer(c, fiber.StatusCreated, copied, nil)
}

// Delete deletes a template
// @Summary Delete template
// @Description Nobody can use the template any more. The documents that were made from it still open.
// @Tags Templates
// @Param id path string true "Template ID"
// @Success 200 {object} object{id=string}
// @Failure 404 {object} map[string]any
// @Router /v1/templates/{id} [delete]
func (h *TemplateHandler) Delete(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}

	if err := h.templateQueries.ArchiveTemplate(c.Context(), authz.From(c).OrgID, id); err != nil {
		return queryFailure(c, err, "Template not found", "Failed to delete template")
	}

	return webutil.Response(c, fiber.StatusOK, "Template deleted", map[string]string{"id": id})
}

// ValidateConditionsRequest request body for validating conditions
type ValidateConditionsRequest struct {
	Fields []models.Field `json:"fields" validate:"required"`
}

// ValidateConditions validates field conditions
// @Summary Validate conditions
// @Description Validates field conditions for logical errors
// @Tags Templates
// @Accept json
// @Produce json
// @Param template_id path string true "Template ID"
// @Param body body ValidateConditionsRequest true "Fields with conditions"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/templates/{template_id}/conditions/validate [post]
func (h *TemplateHandler) ValidateConditions(c fiber.Ctx) error {
	templateID, err := webutil.UUIDParam(c, "template_id")
	if err != nil {
		return err
	}
	if _, err := h.templateQueries.Template(c.Context(), authz.From(c).OrgID, templateID); err != nil {
		return queryFailure(c, err, "Template not found", "Failed to retrieve template")
	}

	var req ValidateConditionsRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	if err := field.ValidateConditions(req.Fields); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, err.Error(), nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Conditions valid", nil)
}

// RegisterRoutes registers all routes for templates
func (h *TemplateHandler) RegisterRoutes(router fiber.Router, once fiber.Handler) {
	// IMPORTANT: Register specific routes BEFORE /:id
	// Otherwise, routes like /folders will be matched by /:id pattern

	read, write := authz.Require(authz.TemplateRead), authz.Require(authz.TemplateWrite)
	self := authz.Require(authz.ProfileManage) // favorites belong to a person

	// Library operations (must be before /:id)
	router.Post("/favorites", self, h.AddToFavorites)
	router.Delete("/favorites/:template_id", self, h.RemoveFromFavorites)

	// Folder operations (must be before /:id)
	router.Get("/folders", read, h.GetFolders)
	router.Post("/folders", write, h.CreateFolder)
	router.Put("/folders/:folder_id", write, h.UpdateFolder)
	router.Delete("/folders/:folder_id", write, h.DeleteFolder)

	// Specific operations (must be before /:id)
	router.Post("/from-file", write, h.CreateFromType)
	router.Post("/:template_id/from-file", write, h.AttachFileToTemplate)

	// Condition validation (must be before /:id)
	router.Post("/:template_id/conditions/validate", write, h.ValidateConditions)

	// Template movement (specific pattern before /:id)
	router.Put("/:template_id/move", write, h.MoveTemplate)

	router.Post("/:id/copy", write, h.Copy)
	router.Post("/:id/pages", write, h.AddPages)

	router.Get("/", read, h.List)
	router.Post("/", write, once, h.Create)
	router.Get("/:id", read, h.Get)
	router.Put("/:id", write, h.UpdateTemplate)
	router.Delete("/:id", write, h.Delete)
}
