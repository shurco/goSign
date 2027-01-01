package api

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/internal/webhooks"
	"github.com/shurco/firmisto/pkg/netguard"
	"github.com/shurco/firmisto/pkg/utils/webutil"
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
	URL     string   `json:"url" validate:"required"`
	Events  []string `json:"events" validate:"required,min=1"`
	Secret  string   `json:"secret"`
	Enabled *bool    `json:"enabled"`
}

// check refuses an event that is never sent, a secret that cannot sign, and an address that the
// server must not call.
func (h *WebhookHandler) check(c fiber.Ctx, req webhookRequest) error {
	for _, event := range req.Events {
		if event != "*" && !slices.Contains(signing.WebhookEvents, event) {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("There is no event %q", event))
		}
	}
	if err := webhooks.CheckSecret(req.Secret); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if err := netguard.CheckURL(c.Context(), req.URL, h.policy); err != nil {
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
// @Description Returns the webhooks of the current organization, the newest first. next_cursor is empty at the end of the list.
// @Tags Webhooks
// @Produce json
// @Param limit query int false "Number of webhooks, at most 100" default(100)
// @Param cursor query string false "next_cursor of the answer before"
// @Success 200 {object} webutil.List[models.Webhook]
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Router /v1/settings/webhooks [get]
func (h *WebhookHandler) List(c fiber.Ctx) error {
	webhooks, err := h.store.ListWebhooks(c.Context(), authz.From(c).OrgID)
	if err != nil {
		return queryFailure(c, err, webhookNotFound, "Failed to retrieve webhooks")
	}

	list, err := pageOf(c, webhooks, func(w models.Webhook) string { return newestFirst(w.CreatedAt, w.ID) })
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "webhooks", list)
}

// Get returns a webhook by ID
// @Summary Get webhook
// @Description Returns a single webhook by ID
// @Tags Webhooks
// @Produce json
// @Param id path string true "Webhook ID"
// @Success 200 {object} models.Webhook
// @Failure 404 {object} map[string]any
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
// @Description Creates a webhook of the current organization. Only this answer has the secret, which is made if the request has none. 400 for an event that does not exist, 400 webhook_url_forbidden if the address leads into the internal network
// @Tags Webhooks
// @Accept json
// @Produce json
// @Param body body webhookRequest true "Webhook data"
// @Success 201 {object} createdWebhook
// @Failure 400 {object} map[string]any
// @Router /v1/settings/webhooks [post]
func (h *WebhookHandler) Create(c fiber.Ctx) error {
	var req webhookRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}
	if err := h.check(c, req); err != nil {
		return err
	}

	webhook := &models.Webhook{
		URL:     req.URL,
		Events:  req.Events,
		Secret:  cmp.Or(req.Secret, webhooks.NewSecret()),
		Enabled: req.enabledOrDefault(),
	}
	if err := h.store.CreateWebhook(c.Context(), authz.From(c).OrgID, webhook); err != nil {
		return queryFailure(c, err, webhookNotFound, "Failed to create webhook")
	}

	return webutil.Response(c, fiber.StatusCreated, "webhook", createdWebhook{webhook, webhook.Secret})
}

// Update updates an existing webhook
// @Summary Update webhook
// @Description Updates a webhook by ID. The answer has no secret, and an empty one in the request keeps the stored one. 400 for an event that does not exist, 400 webhook_url_forbidden if the address leads into the internal network
// @Tags Webhooks
// @Accept json
// @Produce json
// @Param id path string true "Webhook ID"
// @Param body body webhookRequest true "Webhook data"
// @Success 200 {object} models.Webhook
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/settings/webhooks/{id} [put]
func (h *WebhookHandler) Update(c fiber.Ctx) error {
	var req webhookRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}
	if err := h.check(c, req); err != nil {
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
// @Tags Webhooks
// @Param id path string true "Webhook ID"
// @Success 204 "No content"
// @Failure 404 {object} map[string]any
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
