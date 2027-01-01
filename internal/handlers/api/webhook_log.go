package api

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/webhooks"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const deliveryNotFound = "Delivery not found"

// WebhookLogHandler handles the log of the deliveries of a webhook, and what can be done with it:
// another try, a test and a new secret.
type WebhookLogHandler struct {
	pool        *pgxpool.Pool
	hideAnswers bool // the server may send into its internal network, see webhooks.Deliver
}

// NewWebhookLogHandler creates new handler
func NewWebhookLogHandler(pool *pgxpool.Pool, hideAnswers bool) *WebhookLogHandler {
	return &WebhookLogHandler{pool: pool, hideAnswers: hideAnswers}
}

// webhookFailure answers what stopped an action on a webhook of the organization.
func webhookFailure(c fiber.Ctx, err error, notFound, failed string) error {
	if errors.Is(err, webhooks.ErrDisabled) {
		return webutil.NewError(fiber.StatusConflict, webutil.CodeWebhookDisabled, err.Error())
	}
	return queryFailure(c, err, notFound, failed)
}

// List returns a part of the log of a webhook
// @Summary List webhook deliveries
// @Description Returns what was sent to the webhook in the last 30 days, the newest first. next_cursor is empty at the end of the list.
// @Tags Webhooks
// @Produce json
// @Param id path string true "Webhook ID"
// @Param limit query int false "Number of deliveries, at most 100" default(20)
// @Param cursor query string false "next_cursor of the answer before"
// @Success 200 {object} webutil.List[models.DeliverySummary]
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/settings/webhooks/{id}/deliveries [get]
func (h *WebhookLogHandler) List(c fiber.Ctx) error {
	after, err := cursorParam(c)
	if err != nil {
		return err
	}
	q := queries.NewWebhookQueries(h.pool)
	hook, err := q.GetWebhook(c.Context(), authz.From(c).OrgID, c.Params("id"))
	if err != nil {
		return queryFailure(c, err, webhookNotFound, "Failed to retrieve webhook")
	}
	deliveries, next, err := q.ListDeliveries(c.Context(), hook.OrganizationID, hook.ID, after, limitParam(c, 20))
	if err != nil {
		return queryFailure(c, err, webhookNotFound, "Failed to retrieve deliveries")
	}
	return webutil.Response(c, fiber.StatusOK, "deliveries", webutil.NewList(deliveries, next))
}

// Get returns one delivery with its body and its tries
// @Summary Get webhook delivery
// @Description Returns the body that was sent and the last ten tries, with the first 1 KB of each answer. The answers are not kept if the server may send webhooks into its internal network
// @Tags Webhooks
// @Produce json
// @Param id path string true "Webhook ID"
// @Param delivery_id path string true "Delivery ID"
// @Success 200 {object} models.WebhookDelivery
// @Failure 404 {object} map[string]any
// @Router /v1/settings/webhooks/{id}/deliveries/{delivery_id} [get]
func (h *WebhookLogHandler) Get(c fiber.Ctx) error {
	q := queries.NewWebhookQueries(h.pool)
	orgID := authz.From(c).OrgID
	hook, err := q.GetWebhook(c.Context(), orgID, c.Params("id"))
	if err != nil {
		return queryFailure(c, err, webhookNotFound, "Failed to retrieve webhook")
	}
	delivery, err := q.GetDelivery(c.Context(), orgID, c.Params("delivery_id"))
	if err != nil {
		return queryFailure(c, err, deliveryNotFound, "Failed to retrieve the delivery")
	}
	if delivery.WebhookID != hook.ID {
		return webutil.Response(c, fiber.StatusNotFound, deliveryNotFound, nil)
	}
	if h.hideAnswers {
		hide(delivery.Attempts) // also what was kept before the setting
	}
	return webutil.Response(c, fiber.StatusOK, "delivery", delivery)
}

// hide takes the answers of the receiver out of the tries.
func hide(attempts []models.DeliveryAttempt) {
	for i := range attempts {
		if attempts[i].Status != 0 {
			attempts[i].Response, attempts[i].ResponseNotKept = "", true
		}
	}
}

// Replay sends one delivery again
// @Summary Replay webhook delivery
// @Description Sends a delivery again with the same header webhook-id: a delivered or failed one in another round of tries, a waiting one at once. 409 webhook_disabled if the webhook is switched off
// @Tags Webhooks
// @Produce json
// @Param id path string true "Webhook ID"
// @Param delivery_id path string true "Delivery ID"
// @Success 200 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Router /v1/settings/webhooks/{id}/deliveries/{delivery_id}/replay [post]
func (h *WebhookLogHandler) Replay(c fiber.Ctx) error {
	err := webhooks.Replay(c.Context(), h.pool, authz.From(c).OrgID, c.Params("id"), c.Params("delivery_id"))
	if err != nil {
		return webhookFailure(c, err, deliveryNotFound, "Failed to replay the delivery")
	}
	return webutil.Response(c, fiber.StatusOK, "replay", map[string]any{})
}

type replayRequest struct {
	Since time.Time `json:"since" validate:"required"`
}

type replayAnswer struct {
	Replayed int `json:"replayed"`
}

// ReplayFailed sends the failed deliveries again
// @Summary Replay failed webhook deliveries
// @Description Sends again every failed delivery of an event from since on. 409 webhook_disabled if the webhook is switched off
// @Tags Webhooks
// @Accept json
// @Produce json
// @Param id path string true "Webhook ID"
// @Param body body replayRequest true "From when, RFC 3339"
// @Success 200 {object} replayAnswer
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Router /v1/settings/webhooks/{id}/replay [post]
func (h *WebhookLogHandler) ReplayFailed(c fiber.Ctx) error {
	var req replayRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}
	count, err := webhooks.ReplayFailed(c.Context(), h.pool, authz.From(c).OrgID, c.Params("id"), req.Since)
	if err != nil {
		return webhookFailure(c, err, webhookNotFound, "Failed to replay the deliveries")
	}
	return webutil.Response(c, fiber.StatusOK, "replay", replayAnswer{count})
}

type testAnswer struct {
	DeliveryID string `json:"delivery_id"`
}

// Test sends the event ping
// @Summary Test webhook
// @Description Sends the event ping to the webhook. The delivery of the answer shows what came of it. 409 webhook_disabled if the webhook is switched off
// @Tags Webhooks
// @Produce json
// @Param id path string true "Webhook ID"
// @Success 200 {object} testAnswer
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Router /v1/settings/webhooks/{id}/test [post]
func (h *WebhookLogHandler) Test(c fiber.Ctx) error {
	id, err := webhooks.Ping(c.Context(), h.pool, authz.From(c).OrgID, c.Params("id"))
	if err != nil {
		return webhookFailure(c, err, webhookNotFound, "Failed to test the webhook")
	}
	return webutil.Response(c, fiber.StatusOK, "test", testAnswer{id})
}

// rotatedWebhook is an answer with a secret. Nobody can read it later.
type rotatedWebhook struct {
	*models.Webhook
	Secret        string     `json:"secret"`
	PreviousUntil *time.Time `json:"previous_until,omitempty"` // until then the secret before signs too
}

// RotateSecret makes a new signing secret
// @Summary Rotate webhook secret
// @Description Makes a new secret and returns it this once. For 24 hours every delivery has two signatures, of the new secret and of the one before
// @Tags Webhooks
// @Produce json
// @Param id path string true "Webhook ID"
// @Success 200 {object} rotatedWebhook
// @Failure 404 {object} map[string]any
// @Router /v1/settings/webhooks/{id}/rotate-secret [post]
func (h *WebhookLogHandler) RotateSecret(c fiber.Ctx) error {
	secret := webhooks.NewSecret()
	hook, until, err := queries.NewWebhookQueries(h.pool).RotateSecret(c.Context(), authz.From(c).OrgID, c.Params("id"), secret)
	if err != nil {
		return queryFailure(c, err, webhookNotFound, "Failed to rotate the secret")
	}
	return webutil.Response(c, fiber.StatusOK, "webhook", rotatedWebhook{hook, secret, until})
}

// RegisterRoutes registers the routes of the log next to those of the webhooks
func (h *WebhookLogHandler) RegisterRoutes(router fiber.Router) {
	manage := authz.Require(authz.WebhookManage)
	router.Get("/:id/deliveries", manage, h.List)
	router.Get("/:id/deliveries/:delivery_id", manage, h.Get)
	router.Post("/:id/deliveries/:delivery_id/replay", manage, h.Replay)
	router.Post("/:id/replay", manage, h.ReplayFailed)
	router.Post("/:id/test", manage, h.Test)
	router.Post("/:id/rotate-secret", manage, h.RotateSecret)
}
