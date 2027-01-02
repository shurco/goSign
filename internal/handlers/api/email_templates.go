package api

import (
	"context"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// EmailTemplateHandler shows the emails of Firmisto and lets an organization write some of them itself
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

// templates returns the texts that the organization sends: its own ones and the built-in ones.
func (h *EmailTemplateHandler) templates(ctx context.Context, orgID string, names, locales []string) ([]models.EmailTemplate, error) {
	own, err := h.emailTemplateQueries.GetEmailTemplates(ctx, orgID, names, locales)
	if err != nil {
		return nil, err
	}
	templates := make([]models.EmailTemplate, 0, len(names)*len(locales))
	for _, name := range names {
		for _, locale := range locales {
			builtIn := mail.BuiltIn(name, locale)
			template := models.EmailTemplate{Name: name, Locale: locale, Subject: builtIn.Subject, Content: builtIn.Content}
			i := slices.IndexFunc(own, func(t models.EmailTemplate) bool { return t.Name == name && t.Locale == locale })
			if i >= 0 && mail.Editable(name) {
				template = own[i]
			}
			template.Editable = mail.Editable(name)
			templates = append(templates, template)
		}
	}
	return templates, nil
}

// GetAllEmailTemplates returns all emails in all languages
// @Summary Get all email templates
// @Description Returns all emails in all languages. custom marks the ones that the organization has written, editable the ones that it can write.
// @Tags email-templates
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/settings/email/templates [get]
func (h *EmailTemplateHandler) GetAllEmailTemplates(c fiber.Ctx) error {
	templates, err := h.templates(c.Context(), authz.From(c).OrgID, mail.Names, mail.Locales)
	if err != nil {
		return queryFailure(c, err, emailTemplateNotFound, "Failed to get email templates")
	}

	return webutil.Response(c, fiber.StatusOK, "Email templates retrieved successfully", map[string]any{
		"templates": templates,
	})
}

// emailTemplateKey reads which email in which language the request is about.
func emailTemplateKey(c fiber.Ctx) (name, locale string, err error) {
	name = c.Params("name")
	if !slices.Contains(mail.Names, name) {
		return "", "", fiber.NewError(fiber.StatusNotFound, emailTemplateNotFound)
	}
	locale = mail.Locale(c.Query("locale"))
	if locale == "" {
		return "", "", fiber.NewError(fiber.StatusBadRequest, "locale must be one of "+strings.Join(mail.Locales, ", "))
	}
	return name, locale, nil
}

// editableTemplateKey is emailTemplateKey for a change.
func editableTemplateKey(c fiber.Ctx) (name, locale string, err error) {
	name, locale, err = emailTemplateKey(c)
	if err == nil && !mail.Editable(name) {
		err = webutil.NewError(fiber.StatusConflict, webutil.CodeEmailTemplateProtected, "This email lets people in, so its text cannot be changed")
	}
	return name, locale, err
}

func (h *EmailTemplateHandler) respond(c fiber.Ctx, name, locale, message string) error {
	templates, err := h.templates(c.Context(), authz.From(c).OrgID, []string{name}, []string{locale})
	if err != nil {
		return queryFailure(c, err, emailTemplateNotFound, "Failed to get email template")
	}
	return webutil.Response(c, fiber.StatusOK, message, map[string]any{
		"template": templates[0],
	})
}

// GetEmailTemplate returns one email in one language
// @Summary Get email template
// @Description Returns the text that the organization sends in the language: its own one or the built-in one
// @Tags email-templates
// @Produce json
// @Param name path string true "Email: base, invitation, reminder, completed, declined, expired, verify_email, password_reset, change_email, org_invite, email_changed, two_factor_on, two_factor_off, two_factor_wrong_codes, recovery_code_used, recovery_codes_replaced or sign_in_linked"
// @Param locale query string true "Language: en, ru, es, fr, de, it or pt"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/settings/email/templates/{name} [get]
func (h *EmailTemplateHandler) GetEmailTemplate(c fiber.Ctx) error {
	name, locale, err := emailTemplateKey(c)
	if err != nil {
		return err
	}
	return h.respond(c, name, locale, "Email template retrieved successfully")
}

// SaveEmailTemplate replaces an email of the organization in one language
// @Summary Replace email template
// @Description Replaces the text of base, invitation, reminder, completed, declined or expired for the organization. An empty subject keeps the built-in one.
// @Tags email-templates
// @Accept json
// @Produce json
// @Param name path string true "Email: base, invitation, reminder, completed, declined or expired"
// @Param locale query string true "Language: en, ru, es, fr, de, it or pt"
// @Param body body models.EmailTemplateRequest true "Email template data"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/settings/email/templates/{name} [put]
func (h *EmailTemplateHandler) SaveEmailTemplate(c fiber.Ctx) error {
	name, locale, err := editableTemplateKey(c)
	if err != nil {
		return err
	}
	var req models.EmailTemplateRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}
	if err := mail.Check(name, mail.Template(req)); err != nil {
		return webutil.NewError(fiber.StatusBadRequest, webutil.CodeEmailTemplateInvalid, err.Error())
	}

	if err := h.emailTemplateQueries.SaveEmailTemplate(c.Context(), authz.From(c).OrgID, name, locale, req.Subject, req.Content); err != nil {
		return queryFailure(c, err, emailTemplateNotFound, "Failed to save email template")
	}
	return h.respond(c, name, locale, "Email template saved successfully")
}

// DeleteEmailTemplate puts back the built-in text of an email in one language
// @Summary Restore email template
// @Description Deletes the text of the organization and returns the built-in one, which is sent from now on
// @Tags email-templates
// @Produce json
// @Param name path string true "Email: base, invitation, reminder, completed, declined or expired"
// @Param locale query string true "Language: en, ru, es, fr, de, it or pt"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/settings/email/templates/{name} [delete]
func (h *EmailTemplateHandler) DeleteEmailTemplate(c fiber.Ctx) error {
	name, locale, err := editableTemplateKey(c)
	if err != nil {
		return err
	}
	if err := h.emailTemplateQueries.DeleteEmailTemplate(c.Context(), authz.From(c).OrgID, name, locale); err != nil {
		return queryFailure(c, err, emailTemplateNotFound, "Failed to delete email template")
	}
	return h.respond(c, name, locale, "The built-in email template is back")
}

// RegisterRoutes registers email template routes
func (h *EmailTemplateHandler) RegisterRoutes(router fiber.Router) {
	manage := authz.Require(authz.MailTemplateManage)
	router.Get("/", manage, h.GetAllEmailTemplates)
	router.Get("/:name", manage, h.GetEmailTemplate)
	router.Put("/:name", manage, h.SaveEmailTemplate)
	router.Delete("/:name", manage, h.DeleteEmailTemplate)
}
