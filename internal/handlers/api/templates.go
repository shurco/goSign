package api

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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

const invalidText = "22P02" // the code of PostgreSQL for a value that is not a UUID

// templateFailure answers a failed query: 404 if the organization has no such object, also when
// the id from the body cannot be the id of anything.
func templateFailure(c fiber.Ctx, err error, notFound, failed string) error {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	if errors.Is(err, pgx.ErrNoRows) || ok && pgErr.Code == invalidText {
		return webutil.Response(c, fiber.StatusNotFound, notFound, nil)
	}
	log.Error().Err(err).Str("path", c.Path()).Msg(failed)
	return webutil.Response(c, fiber.StatusInternalServerError, failed, nil)
}

// List returns a page of the templates of the organization
// @Summary List templates
// @Description Returns the templates of the organization, the last changed first
// @Tags templates
// @Produce json
// @Param query query string false "Search query"
// @Param page query int false "Page number" default(1)
// @Param page_size query int false "Page size" default(20)
// @Success 200 {object} map[string]any
// @Router /v1/templates [get]
func (h *TemplateHandler) List(c fiber.Ctx) error {
	principal := authz.From(c)
	page, pageSize := pageParams(c)

	result, err := h.templateQueries.SearchTemplates(c.Context(), principal.OrgID, queries.TemplateSearchRequest{
		Query:  c.Query("query"),
		UserID: principal.UserID,
		Limit:  pageSize,
		Offset: (page - 1) * pageSize,
	})
	if err != nil {
		return templateFailure(c, err, "Template not found", "Failed to retrieve templates")
	}

	return webutil.Response(c, fiber.StatusOK, "template", pageOf(result.Templates, result.Total, page, pageSize))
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
		return templateFailure(c, err, "Template not found", "Failed to retrieve template")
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
		Query:     c.Query("query"),
		Category:  c.Query("category"),
		UserID:    principal.UserID,
		SortBy:    c.Query("sort_by"),
		SortOrder: c.Query("sort_order"),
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
	if req.Favorites && principal.UserID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "An API key has no favorites", nil)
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
	result, err := h.templateQueries.SearchTemplates(c.Context(), principal.OrgID, req)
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
// @Failure 404 {object} map[string]any
// @Router /v1/templates/:id/conditions/validate [post]
func (h *TemplateHandler) ValidateConditions(c fiber.Ctx) error {
	templateID, err := webutil.UUIDParam(c, "template_id")
	if err != nil {
		return err
	}
	if _, err := h.templateQueries.Template(c.Context(), authz.From(c).OrgID, templateID); err != nil {
		return templateFailure(c, err, "Template not found", "Failed to retrieve template")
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

// UpdateTemplate handles partial updates for template editor.
// It distinguishes between "field not provided" and "provided empty/null", which is required
// to safely persist editor changes (schema/fields/submitters) without wiping
// other columns unintentionally.
func (h *TemplateHandler) UpdateTemplate(c fiber.Ctx) error {
	templateID, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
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

	err = h.templateQueries.UpdateTemplatePatch(c.Context(), authz.From(c).OrgID, templateID, patch)
	if errors.Is(err, queries.ErrForeignAttachment) {
		return webutil.Response(c, fiber.StatusBadRequest, "The schema has a page that does not belong to the template", nil)
	}
	if err != nil {
		return templateFailure(c, err, "Template not found", "Failed to update template")
	}

	return webutil.Response(c, fiber.StatusOK, "template", map[string]any{"id": templateID})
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
