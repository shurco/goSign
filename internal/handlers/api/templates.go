package api

import (
	"encoding/json"
	"strconv"
	"strings"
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
	*ResourceHandler[models.Template] // embed generic CRUD
	templateQueries                   *queries.TemplateQueries
}

// NewTemplateHandler creates new handler
func NewTemplateHandler(repo ResourceRepository[models.Template], templateQueries *queries.TemplateQueries) *TemplateHandler {
	return &TemplateHandler{
		ResourceHandler: NewResourceHandler("template", repo),
		templateQueries: templateQueries,
	}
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
		ID:             uuid.New().String(),
		Slug:           uuid.New().String(),
		OrganizationID: authz.From(c).OrgID,
		Name:           req.Name,
		Source:         "web", // Required field - source of template creation
		Submitters:     []models.Submitter{},
		Fields:         []models.Field{},
		Schema:         []models.Schema{},
		Documents:      []models.Document{},
		Settings:       &models.TemplateSettings{}, // Required field - initialize with default settings
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	// Set category if provided
	if req.Category != nil && *req.Category != "" {
		template.Category = *req.Category
	}

	// Save template using templateQueries (repository.Create is not implemented)
	if err := h.templateQueries.CreateTemplate(c.Context(), template); err != nil {
		log.Error().Err(err).Msg("Failed to create empty template")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to create template", nil)
	}

	return webutil.Response(c, fiber.StatusCreated, "template", template)
}

// CloneRequest request body for cloning template
type CloneRequest struct {
	TemplateID string `json:"template_id" validate:"required"`
	Name       string `json:"name,omitempty"`
}

// Clone clones existing template
// @Summary Clone template
// @Description Creates a copy of an existing template
// @Tags templates
// @Accept json
// @Produce json
// @Param body body CloneRequest true "Clone request"
// @Success 201 {object} models.Template
// @Failure 400 {object} map[string]any
// @Router /api/templates/clone [post]
func (h *TemplateHandler) Clone(c fiber.Ctx) error {
	var req CloneRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if req.TemplateID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "template_id is required", nil)
	}

	// Get source template
	original, err := h.repository.Get(req.TemplateID)
	if err != nil {
		log.Error().Err(err).Str("template_id", req.TemplateID).Msg("Failed to get template")
		return webutil.Response(c, fiber.StatusNotFound, "Template not found", nil)
	}

	// Create copy
	cloned := *original
	cloned.ID = uuid.New().String()
	if req.Name != "" {
		cloned.Name = req.Name
	} else {
		cloned.Name = original.Name + " (Copy)"
	}

	// Save clone
	if err := h.repository.Create(&cloned); err != nil {
		log.Error().Err(err).Msg("Failed to clone template")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to clone template", nil)
	}

	return webutil.Response(c, fiber.StatusCreated, "template", cloned)
}

// SearchTemplates searches templates with filters
// @Summary Search templates
// @Description Search templates with filters, pagination and sorting
// @Tags templates
// @Accept json
// @Produce json
// @Param query query string false "Search query"
// @Param category query string false "Category filter"
// @Param tags query []string false "Tags filter (comma-separated)"
// @Param favorites query bool false "Show only favorites"
// @Param limit query int false "Limit (default 20, max 100)"
// @Param offset query int false "Offset for pagination"
// @Param sort_by query string false "Sort by field (name, created_at, updated_at)"
// @Param sort_order query string false "Sort order (asc, desc)"
// @Success 200 {object} queries.TemplateSearchResult
// @Failure 400 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/templates/search [get]
func (h *TemplateHandler) SearchTemplates(c fiber.Ctx) error {
	principal := authz.From(c)

	// Parse query parameters
	req := queries.TemplateSearchRequest{
		Query:          c.Query("query"),
		Category:       c.Query("category"),
		OrganizationID: principal.OrgID,
		UserID:         principal.UserID,
		SortBy:         c.Query("sort_by"),
		SortOrder:      c.Query("sort_order"),
	}

	// Parse tags (comma-separated)
	if tagsStr := c.Query("tags"); tagsStr != "" {
		req.Tags = strings.Split(tagsStr, ",")
		for i, tag := range req.Tags {
			req.Tags[i] = strings.TrimSpace(tag)
		}
	}

	// Parse favorites flag
	if favoritesStr := c.Query("favorites"); favoritesStr != "" {
		req.Favorites = favoritesStr == "true"
	}

	// Parse pagination
	limit, err := strconv.Atoi(c.Query("limit", "20"))
	if err != nil || limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	req.Limit = limit

	offset, err := strconv.Atoi(c.Query("offset", "0"))
	if err != nil || offset < 0 {
		offset = 0
	}
	req.Offset = offset

	// Search templates
	result, err := h.templateQueries.SearchTemplates(c.Context(), req)
	if err != nil {
		log.Error().Err(err).Msg("Failed to search templates")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to search templates", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "templates", result)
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
// @Router /v1/templates/:id/conditions/validate [post]
func (h *TemplateHandler) ValidateConditions(c fiber.Ctx) error {
	var req ValidateConditionsRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if err := field.ValidateConditions(req.Fields); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, err.Error(), nil)
	}

	return webutil.Response(c, fiber.StatusOK, "Conditions valid", nil)
}

// UpdateTemplate handles partial updates for template editor.
// This endpoint exists because the generic CRUD update cannot distinguish
// between "field not provided" and "provided empty/null", which is required
// to safely persist editor changes (schema/fields/submitters) without wiping
// other columns unintentionally.
func (h *TemplateHandler) UpdateTemplate(c fiber.Ctx) error {
	templateID := c.Params("id")
	if templateID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "ID is required", nil)
	}

	if h.templateQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Template queries not initialized", nil)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(c.Body(), &raw); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	patch := queries.TemplateUpdatePatch{}

	// name (optional)
	if b, ok := raw["name"]; ok {
		// allow empty string names? editor shouldn't send it, but keep validation in DB constraints
		var name string
		if err := json.Unmarshal(b, &name); err != nil {
			return webutil.Response(c, fiber.StatusBadRequest, "Invalid name", nil)
		}
		patch.Name = &name
	}

	// category (optional, supports null)
	if b, ok := raw["category"]; ok {
		patch.CategoryProvided = true
		if string(b) == "null" {
			patch.Category = nil
		} else {
			var category string
			if err := json.Unmarshal(b, &category); err != nil {
				return webutil.Response(c, fiber.StatusBadRequest, "Invalid category", nil)
			}
			// Empty string treated as NULL (clear)
			if category == "" {
				patch.Category = nil
			} else {
				patch.Category = &category
			}
		}
	}

	// schema (optional)
	if b, ok := raw["schema"]; ok {
		if string(b) == "null" {
			empty := []models.Schema{}
			patch.Schema = &empty
		} else {
			var schema []models.Schema
			if err := json.Unmarshal(b, &schema); err != nil {
				return webutil.Response(c, fiber.StatusBadRequest, "Invalid schema", nil)
			}
			patch.Schema = &schema
		}
	}

	// fields (optional)
	if b, ok := raw["fields"]; ok {
		if string(b) == "null" {
			empty := []models.Field{}
			patch.Fields = &empty
		} else {
			var fields []models.Field
			if err := json.Unmarshal(b, &fields); err != nil {
				return webutil.Response(c, fiber.StatusBadRequest, "Invalid fields", nil)
			}
			patch.Fields = &fields
		}
	}

	// submitters (optional)
	if b, ok := raw["submitters"]; ok {
		if string(b) == "null" {
			empty := []models.Submitter{}
			patch.Submitters = &empty
		} else {
			var submitters []models.Submitter
			if err := json.Unmarshal(b, &submitters); err != nil {
				return webutil.Response(c, fiber.StatusBadRequest, "Invalid submitters", nil)
			}
			patch.Submitters = &submitters
		}
	}

	if err := h.templateQueries.UpdateTemplatePatch(c.Context(), templateID, patch); err != nil {
		log.Error().Err(err).Str("template_id", templateID).Msg("Failed to update template")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to update template", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "template", map[string]any{"id": templateID})
}

// RegisterRoutes registers all routes for templates
func (h *TemplateHandler) RegisterRoutes(router fiber.Router) {
	// IMPORTANT: Register specific routes BEFORE generic CRUD routes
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
	router.Post("/clone", write, h.Clone)
	router.Post("/from-file", write, h.CreateFromType)
	router.Post("/:template_id/from-file", write, h.AttachFileToTemplate)

	// Condition validation (must be before /:id)
	router.Post("/:template_id/conditions/validate", write, h.ValidateConditions)

	// Template movement (specific pattern before /:id)
	router.Put("/:template_id/move", write, h.MoveTemplate)

	// Generic CRUD routes:
	// Register explicitly to avoid duplicate PUT /:id (we override update for editor safety).
	router.Get("/", read, h.ResourceHandler.List)
	router.Get("/:id", read, h.ResourceHandler.Get)
	router.Post("/", write, h.ResourceHandler.Create)
	router.Delete("/:id", write, h.ResourceHandler.Delete)

	// Editor update (must be registered and must not be shadowed).
	router.Put("/:id", write, h.UpdateTemplate)
}
