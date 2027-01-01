package api

// The deadline and the reminders: of a new document, of a sent one, and what an organization starts with.

import (
	"encoding/json/v2"
	"errors"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// RegisterSettingsRoutes registers /v1/settings/documents: the deadline and the reminders of new
// documents. Who writes documents reads them, owners and administrators change them.
func (h *DocumentHandler) RegisterSettingsRoutes(router fiber.Router) {
	router.Get("/", authz.Require(authz.OrgRead), h.GetSettings)
	router.Put("/", authz.Require(authz.OrgUpdate), h.PutSettings)
}

// GetSettings returns the defaults of new documents of the organization.
func (h *DocumentHandler) GetSettings(c fiber.Ctx) error {
	defaults, err := h.service.Defaults(c.Context(), authz.From(c).OrgID)
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "settings", defaults)
}

type documentSettingsRequest struct {
	ExpireDays   *int  `json:"expire_days"`
	ReminderDays []int `json:"reminder_days"`
}

// PutSettings replaces the defaults of new documents of the organization.
func (h *DocumentHandler) PutSettings(c fiber.Ctx) error {
	var request documentSettingsRequest
	if err := webutil.BindJSON(c, &request); err != nil {
		return err
	}
	// Both, or a body that forgets one would switch it off.
	if request.ExpireDays == nil || request.ReminderDays == nil {
		return fiber.NewError(fiber.StatusBadRequest, "Give expire_days and reminder_days")
	}
	defaults := signing.Defaults{ExpireDays: *request.ExpireDays, ReminderDays: request.ReminderDays}
	if err := h.service.SetDefaults(c.Context(), authz.From(c).OrgID, defaults); err != nil {
		return err
	}
	return h.GetSettings(c)
}

// updateSent puts the body over the terms of a sent document. Anything else is what only a draft takes.
func (h *DocumentHandler) updateSent(c fiber.Ctx, document *signing.Document) error {
	terms := signing.Terms{
		ExpiresAt: document.ExpiresAt, ReminderDays: document.ReminderDays,
		ExternalID: document.ExternalID, Metadata: document.Metadata,
	}
	if err := json.Unmarshal(c.Body(), &terms, json.RejectUnknownMembers(true)); errors.Is(err, json.ErrUnknownName) {
		return document.DraftOnly()
	} else if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	updated, err := h.service.UpdateSent(c.Context(), authz.From(c), document, terms, signing.MetaOf(c))
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "document", newDocumentAnswer(updated))
}
