package api

import (
	"cmp"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/services"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// APIKeyHandler handles API key operations
type APIKeyHandler struct {
	service *services.APIKeyService
}

const apiKeyNotFound = "API key not found"

// NewAPIKeyHandler creates new API key handler
func NewAPIKeyHandler(service *services.APIKeyService) *APIKeyHandler {
	return &APIKeyHandler{service: service}
}

// RegisterRoutes registers API key routes
func (h *APIKeyHandler) RegisterRoutes(router fiber.Router) {
	manage := authz.Require(authz.APIKeyManage)
	router.Get("/", manage, h.List)
	router.Post("/", manage, h.Create)
	router.Patch("/:id", manage, h.Update)
	router.Delete("/:id", manage, h.Delete)
}

// CreateRequest represents API key creation request
type CreateRequest struct {
	Name string `json:"name" validate:"required"`
	// Role is what the key may do, viewer without it. It cannot be above the role of the creator.
	Role      authz.Role `json:"role,omitempty" validate:"omitempty,oneof=viewer member admin"`
	ExpiresAt *int64     `json:"expires_at,omitempty"` // Unix timestamp
}

// List lists all API keys of the organization
// @Summary List API keys
// @Description Get the API keys of the current organization, the newest first. next_cursor is empty at the end of the list.
// @Tags apikeys
// @Accept json
// @Produce json
// @Param limit query int false "Number of keys, at most 100" default(100)
// @Param cursor query string false "next_cursor of the answer before"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Security BearerAuth
// @Router /v1/settings/api [get]
func (h *APIKeyHandler) List(c fiber.Ctx) error {
	keys, err := h.service.ListKeys(c.Context(), authz.From(c).OrgID)
	if err != nil {
		return queryFailure(c, err, apiKeyNotFound, "Failed to list API keys")
	}

	list, err := pageOf(c, keys, func(k *models.APIKey) string { return newestFirst(k.CreatedAt, k.ID) })
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "API keys retrieved successfully", list)
}

// Create creates new API key
// @Summary Create API key
// @Description Create a new API key of the current organization
// @Tags apikeys
// @Accept json
// @Produce json
// @Param request body CreateRequest true "API key creation request"
// @Success 201 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Security BearerAuth
// @Router /v1/settings/api [post]
func (h *APIKeyHandler) Create(c fiber.Ctx) error {
	var req CreateRequest
	if err := webutil.BindJSON(c, &req, func() { req.Name = strings.TrimSpace(req.Name) }); err != nil {
		return err
	}

	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		t := time.Unix(*req.ExpiresAt, 0)
		// A year above 9999 cannot be written as JSON: the list of keys would fail
		if !t.After(time.Now()) || t.Year() > 9999 {
			return fiber.NewError(fiber.StatusBadRequest, "expires_at is in the past or after the year 9999")
		}
		expiresAt = &t
	}

	p := authz.From(c)
	role := cmp.Or(req.Role, authz.RoleViewer)
	if !p.MayGiveKey(role) {
		return fiber.NewError(fiber.StatusForbidden, "The role of a key cannot be above your own")
	}

	// Generate new API key
	key, apiKey, err := h.service.CreateAPIKey(c.Context(), p.OrgID, req.Name, role, expiresAt)
	if err != nil {
		return queryFailure(c, err, apiKeyNotFound, "Failed to create API key")
	}

	// Return plain key and masked model
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"success": true,
		"message": "API key created successfully. Save this key securely - it won't be shown again.",
		"data": fiber.Map{
			"key":     key, // Plain key - only shown once
			"api_key": apiKey,
		},
	})
}

// UpdateAPIKeyRequest represents API key update request
type UpdateAPIKeyRequest struct {
	Enabled *bool `json:"enabled" validate:"required"`
}

// Update updates API key state (enable/disable)
// @Summary Update API key
// @Description Enable or disable an API key
// @Tags apikeys
// @Accept json
// @Produce json
// @Param id path string true "API key ID"
// @Param body body UpdateAPIKeyRequest true "Update request"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Security BearerAuth
// @Router /v1/settings/api/{id} [patch]
func (h *APIKeyHandler) Update(c fiber.Ctx) error {
	var req UpdateAPIKeyRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	if err := h.service.SetEnabled(c.Context(), authz.From(c).OrgID, c.Params("id"), *req.Enabled); err != nil {
		return queryFailure(c, err, apiKeyNotFound, "Failed to update API key")
	}

	return webutil.Response(c, fiber.StatusOK, "API key updated successfully", nil)
}

// Delete deletes API key
// @Summary Delete API key
// @Description Delete an API key permanently
// @Tags apikeys
// @Accept json
// @Produce json
// @Param id path string true "API key ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Security BearerAuth
// @Router /v1/settings/api/{id} [delete]
func (h *APIKeyHandler) Delete(c fiber.Ctx) error {
	if err := h.service.DeleteKey(c.Context(), authz.From(c).OrgID, c.Params("id")); err != nil {
		return queryFailure(c, err, apiKeyNotFound, "Failed to delete API key")
	}

	return webutil.Response(c, fiber.StatusOK, "API key deleted successfully", nil)
}
