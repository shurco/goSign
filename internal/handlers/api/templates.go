package api

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services/field"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// TemplateHandler handles requests to templates
type TemplateHandler struct {
	templateQueries *queries.TemplateQueries
}

// NewTemplateHandler creates new handler
func NewTemplateHandler(templateQueries *queries.TemplateQueries) *TemplateHandler {
	return &TemplateHandler{templateQueries: templateQueries}
}

// Get returns a template of the organization
// @Summary Get template by ID
// @Tags templates
// @Produce json
// @Param id path string true "Template ID"
// @Success 200 {object} models.Template
// @Failure 404 {object} map[string]any
// @Router /v1/templates/{id} [get]
func (h *TemplateHandler) Get(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}

	template, err := h.templateQueries.Template(c.Context(), authz.From(c).OrgID, id)
	if err != nil {
		return queryFailure(c, err, "Template not found", "Failed to retrieve template")
	}

	return webutil.Response(c, fiber.StatusOK, "template", template)
}

// CreateEmptyTemplateRequest request body for creating empty template
type CreateEmptyTemplateRequest struct {
	Name        string  `json:"name" validate:"required"`
	Description string  `json:"description,omitempty"`
	Category    *string `json:"category,omitempty"`
}

// CreateEmptyTemplate creates an empty template
// @Summary Create empty template
// @Description Creates a new empty template with default structure
// @Tags templates
// @Accept json
// @Produce json
// @Param body body CreateEmptyTemplateRequest true "Create empty template request"
// @Success 201 {object} models.Template
// @Failure 400 {object} map[string]any
// @Router /api/templates/empty [post]
func (h *TemplateHandler) CreateEmptyTemplate(c fiber.Ctx) error {
	var req CreateEmptyTemplateRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if req.Name == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "name is required", nil)
	}

	// Create empty template with all required fields
	template := &models.Template{
		ID:         uuid.New().String(),
		Slug:       uuid.New().String(),
		Name:       req.Name,
		Source:     "web", // Required field - source of template creation
		Submitters: []models.Submitter{},
		Fields:     []models.Field{},
		Schema:     []models.Schema{},
		Documents:  []models.Document{},
		Settings:   &models.TemplateSettings{}, // Required field - initialize with default settings
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}

	// Set category if provided
	if req.Category != nil && *req.Category != "" {
		template.Category = *req.Category
	}

	if err := h.templateQueries.CreateTemplate(c.Context(), authz.From(c).OrgID, template); err != nil {
		log.Error().Err(err).Msg("Failed to create empty template")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to create template", nil)
	}

	return webutil.Response(c, fiber.StatusCreated, "template", template)
}

// ValidateConditionsRequest request body for validating conditions
type ValidateConditionsRequest struct {
	Fields []models.Field `json:"fields" validate:"required"`
}

// ValidateConditions validates field conditions
// @Summary Validate conditions
// @Description Validates field conditions for logical errors
// @Tags templates
// @Accept json
// @Produce json
// @Param body body ValidateConditionsRequest true "Fields with conditions"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/templates/:id/conditions/validate [post]
func (h *TemplateHandler) ValidateConditions(c fiber.Ctx) error {
	templateID, err := webutil.UUIDParam(c, "template_id")
	if err != nil {
		return err
	}
	if _, err := h.templateQueries.Template(c.Context(), authz.From(c).OrgID, templateID); err != nil {
		return queryFailure(c, err, "Template not found", "Failed to retrieve template")
	}

	var req ValidateConditionsRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if err := field.ValidateConditions(req.Fields); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, err.Error(), nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Conditions valid", nil)
}

// RegisterRoutes registers all routes for templates
func (h *TemplateHandler) RegisterRoutes(router fiber.Router) {
	// IMPORTANT: Register specific routes BEFORE /:id
	// Otherwise, routes like /search will be matched by /:id pattern

	read, write := authz.Require(authz.TemplateRead), authz.Require(authz.TemplateWrite)
	self := authz.Require(authz.ProfileManage) // favorites belong to a person

	// Library operations (must be before /:id)
	router.Get("/search", read, h.SearchTemplates)
	router.Get("/favorites", self, h.GetUserFavorites)
	router.Post("/favorites", self, h.AddToFavorites)
	router.Delete("/favorites/:template_id", self, h.RemoveFromFavorites)

	// Folder operations (must be before /:id)
	router.Get("/folders", read, h.GetFolders)
	router.Post("/folders", write, h.CreateFolder)
	router.Put("/folders/:folder_id", write, h.UpdateFolder)
	router.Delete("/folders/:folder_id", write, h.DeleteFolder)

	// Specific operations (must be before /:id)
	router.Post("/empty", write, h.CreateEmptyTemplate)
	router.Post("/from-file", write, h.CreateFromType)
	router.Post("/:template_id/from-file", write, h.AttachFileToTemplate)

	// Condition validation (must be before /:id)
	router.Post("/:template_id/conditions/validate", write, h.ValidateConditions)

	// Template movement (specific pattern before /:id)
	router.Put("/:template_id/move", write, h.MoveTemplate)

	router.Get("/", read, h.List)
	router.Get("/:id", read, h.Get)
	router.Put("/:id", write, h.UpdateTemplate)
}
