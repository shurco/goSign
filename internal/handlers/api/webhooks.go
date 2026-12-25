package api

import (
	"cmp"
	"context"
	"crypto/rand"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/netguard"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// WebhookStore is the persistence contract used by WebhookHandler.
// Implemented by *queries.WebhookQueries.
type WebhookStore interface {
	ListWebhooks(ctx context.Context, orgID string) ([]models.Webhook, error)
	GetWebhook(ctx context.Context, orgID, id string) (*models.Webhook, error)
	CreateWebhook(ctx context.Context, orgID string, webhook *models.Webhook) error
	UpdateWebhook(ctx context.Context, orgID string, webhook *models.Webhook) error
	DeleteWebhook(ctx context.Context, orgID, id string) error
}

const webhookNotFound = "Webhook not found"

// WebhookHandler handles the webhooks of an organization
type WebhookHandler struct {
	store  WebhookStore
	policy netguard.Policy // where webhooks may lead
}

// NewWebhookHandler creates new handler
func NewWebhookHandler(store WebhookStore, policy netguard.Policy) *WebhookHandler {
	return &WebhookHandler{store: store, policy: policy}
}

// createdWebhook is the only answer with the secret. Nobody can read it later.
type createdWebhook struct {
	*models.Webhook
	Secret string `json:"secret"`
}

// webhookRequest is the create/update payload. With an empty secret, create makes one and update keeps
// the stored one.
type webhookRequest struct {
	URL     string   `json:"url"`
	Events  []string `json:"events"`
	Secret  string   `json:"secret"`
	Enabled *bool    `json:"enabled"`
}

func (r *webhookRequest) validate() string {
	if r.URL == "" {
		return "url is required"
	}
	if len(r.Events) == 0 {
		return "at least one event is required"
	}
	return ""
}

// checkURL refuses an address that the server must not call.
func (h *WebhookHandler) checkURL(c fiber.Ctx, address string) error {
	if err := netguard.CheckURL(c.Context(), address, h.policy); err != nil {
		return webutil.NewError(fiber.StatusBadRequest, webutil.CodeWebhookURLForbidden, err.Error())
	}
	return nil
}

// enabledOrDefault returns the requested enabled state, defaulting to true.
func (r *webhookRequest) enabledOrDefault() bool {
	return r.Enabled == nil || *r.Enabled
}

// List returns all webhooks of the organization
// @Summary List webhooks
// @Description Returns all webhooks of the current organization
// @Tags webhooks
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Security BearerAuth
// @Security ApiKeyAuth
// @Router /v1/settings/webhooks [get]
func (h *WebhookHandler) List(c fiber.Ctx) error {
	webhooks, err := h.store.ListWebhooks(c.Context(), authz.From(c).OrgID)
	if err != nil {
		return queryFailure(c, err, webhookNotFound, "Failed to retrieve webhooks")
	}

	return webutil.Response(c, fiber.StatusOK, "webhooks", map[string]any{
		"items": webhooks,
		"total": len(webhooks),
	})
}

// Get returns a webhook by ID
// @Summary Get webhook
// @Description Returns a single webhook by ID
// @Tags webhooks
// @Produce json
// @Param id path string true "Webhook ID"
// @Success 200 {object} models.Webhook
// @Failure 404 {object} map[string]any
// @Security BearerAuth
// @Security ApiKeyAuth
// @Router /v1/settings/webhooks/{id} [get]
func (h *WebhookHandler) Get(c fiber.Ctx) error {
	webhook, err := h.store.GetWebhook(c.Context(), authz.From(c).OrgID, c.Params("id"))
	if err != nil {
		return queryFailure(c, err, webhookNotFound, "Failed to retrieve webhook")
	}

	return webutil.Response(c, fiber.StatusOK, "webhook", webhook)
}

// Create creates a new webhook
// @Summary Create webhook
// @Description Creates a webhook of the current organization. Only this answer has the secret, which is made if the request has none. 400 webhook_url_forbidden if the address leads into the internal network
// @Tags webhooks
// @Accept json
// @Produce json
// @Param body body webhookRequest true "Webhook data"
// @Success 201 {object} createdWebhook
// @Failure 400 {object} map[string]any
// @Security BearerAuth
// @Security ApiKeyAuth
// @Router /v1/settings/webhooks [post]
func (h *WebhookHandler) Create(c fiber.Ctx) error {
	var req webhookRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}
	if msg := req.validate(); msg != "" {
		return webutil.Response(c, fiber.StatusBadRequest, msg, nil)
	}
	if err := h.checkURL(c, req.URL); err != nil {
		return err
	}

	webhook := &models.Webhook{
		URL:     req.URL,
		Events:  req.Events,
		Secret:  cmp.Or(req.Secret, rand.Text()),
		Enabled: req.enabledOrDefault(),
	}
	if err := h.store.CreateWebhook(c.Context(), authz.From(c).OrgID, webhook); err != nil {
		return queryFailure(c, err, webhookNotFound, "Failed to create webhook")
	}

	return webutil.Response(c, fiber.StatusCreated, "webhook", createdWebhook{webhook, webhook.Secret})
}

// Update updates an existing webhook
// @Summary Update webhook
// @Description Updates a webhook by ID. The answer has no secret, and an empty one in the request keeps the stored one. 400 webhook_url_forbidden if the address leads into the internal network
// @Tags webhooks
// @Accept json
// @Produce json
// @Param id path string true "Webhook ID"
// @Param body body webhookRequest true "Webhook data"
// @Success 200 {object} models.Webhook
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Security BearerAuth
// @Security ApiKeyAuth
// @Router /v1/settings/webhooks/{id} [put]
func (h *WebhookHandler) Update(c fiber.Ctx) error {
	var req webhookRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}
	if msg := req.validate(); msg != "" {
		return webutil.Response(c, fiber.StatusBadRequest, msg, nil)
	}
	if err := h.checkURL(c, req.URL); err != nil {
		return err
	}

	webhook := &models.Webhook{
		ID:      c.Params("id"),
		URL:     req.URL,
		Events:  req.Events,
		Secret:  req.Secret,
		Enabled: req.enabledOrDefault(),
	}
	if err := h.store.UpdateWebhook(c.Context(), authz.From(c).OrgID, webhook); err != nil {
		return queryFailure(c, err, webhookNotFound, "Failed to update webhook")
	}

	return webutil.Response(c, fiber.StatusOK, "webhook", webhook)
}

// Delete removes a webhook
// @Summary Delete webhook
// @Description Deletes a webhook by ID
// @Tags webhooks
// @Param id path string true "Webhook ID"
// @Success 204 "No content"
// @Failure 404 {object} map[string]any
// @Security BearerAuth
// @Security ApiKeyAuth
// @Router /v1/settings/webhooks/{id} [delete]
func (h *WebhookHandler) Delete(c fiber.Ctx) error {
	if err := h.store.DeleteWebhook(c.Context(), authz.From(c).OrgID, c.Params("id")); err != nil {
		return queryFailure(c, err, webhookNotFound, "Failed to delete webhook")
	}

	return c.SendStatus(fiber.StatusNoContent)
}

// RegisterRoutes registers all routes for webhooks
func (h *WebhookHandler) RegisterRoutes(router fiber.Router) {
	manage := authz.Require(authz.WebhookManage)
	router.Get("/", manage, h.List)
	router.Get("/:id", manage, h.Get)
	router.Post("/", manage, h.Create)
	router.Put("/:id", manage, h.Update)
	router.Delete("/:id", manage, h.Delete)
}
