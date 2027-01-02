package api

import (
	"encoding/json"
	"errors"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const (
	maxTemplateName = 255     // characters, the column
	maxCategory     = 100     // characters, the column
	maxFormBody     = 4 << 20 // bytes of a request with a form. 500 fields take far less.
)

var errBodyTooLarge = fiber.NewError(fiber.StatusRequestEntityTooLarge, "The request is larger than 4 MB")

// checkFormBody refuses a request that may have a form and is too large, before it is read as JSON.
func checkFormBody(c fiber.Ctx) error {
	if len(c.Body()) > maxFormBody { // the size is the one after decompression
		return errBodyTooLarge
	}
	return nil
}

// templateChange is the body of an update. A key that is not there stays nil and changes nothing.
type templateChange struct {
	Name     *string       `json:"name"`
	Content  *docform.Form `json:"content"`
	Revision int64         `json:"revision"` // of the template that the change was made from
	Category *string       `json:"-"`        // nil clears it, if categoryGiven
}

// readTemplateChange reads the body. A category that is null or empty clears the column, so the key itself
// matters, and a struct cannot tell it.
func readTemplateChange(body []byte) (change templateChange, categoryGiven bool, err error) {
	var keys map[string]json.RawMessage
	if json.Unmarshal(body, &keys) != nil || json.Unmarshal(body, &change) != nil {
		return change, false, fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	// An old client would take a 200 for a save of all that it has sent.
	for _, old := range []string{"schema", "fields", "submitters"} {
		if _, sent := keys[old]; sent {
			return change, false, fiber.NewError(fiber.StatusBadRequest, "The form of a template is in content, "+old+" is not taken any more")
		}
	}
	raw, categoryGiven := keys["category"]
	if categoryGiven {
		if json.Unmarshal(raw, &change.Category) != nil {
			return change, false, fiber.NewError(fiber.StatusBadRequest, "Invalid category")
		}
		if change.Category != nil && *change.Category == "" {
			change.Category = nil
		}
	}
	return change, categoryGiven, nil
}

// check refuses what cannot be stored.
func (change templateChange) check() error {
	if change.Name != nil && (*change.Name == "" || utf8.RuneCountInString(*change.Name) > maxTemplateName) {
		return fiber.NewError(fiber.StatusBadRequest, "A name has 1 to 255 characters")
	}
	// The category is written after the form, so it has to be right before.
	if change.Category != nil && utf8.RuneCountInString(*change.Category) > maxCategory {
		return fiber.NewError(fiber.StatusBadRequest, "A category has at most 100 characters")
	}
	if change.Content == nil {
		return nil
	}
	if change.Revision < 1 {
		return fiber.NewError(fiber.StatusBadRequest, "The content needs the revision that it was made from")
	}
	if problems := change.Content.CheckShape(); len(problems) > 0 {
		return webutil.NewErrorData(fiber.StatusUnprocessableEntity, webutil.CodeFieldsInvalid,
			"The template cannot be saved", map[string]any{"fields": docform.ByField(problems)})
	}
	change.Content.Tidy()
	return nil
}

// UpdateTemplate changes the name, the form and the category of a template, those that the request has.
//
// @Summary Update template
// @Description Changes what the body has. content is the whole form and needs revision. 409 template_changed: somebody has changed the template since that revision. 422 fields_invalid: data.fields has a text for each wrong field, and for the form as a whole under an empty key
// @Tags Templates
// @Accept json
// @Produce json
// @Param id path string true "Template ID"
// @Param body body templateChange true "name, content, revision, category"
// @Success 200 {object} object{id=string,revision=int} "id, and the new revision if name or content changed"
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Failure 413 {object} map[string]any
// @Failure 422 {object} map[string]any
// @Router /v1/templates/{id} [put]
func (h *TemplateHandler) UpdateTemplate(c fiber.Ctx) error {
	templateID, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	if err := checkFormBody(c); err != nil {
		return err
	}
	change, categoryGiven, err := readTemplateChange(c.Body())
	if err != nil {
		return err
	}

	orgID := authz.From(c).OrgID
	form := change.Name != nil || change.Content != nil // what has a revision
	if !form && !categoryGiven {
		if _, err := h.templateQueries.Template(c.Context(), orgID, templateID); err != nil {
			return queryFailure(c, err, "Template not found", "Failed to retrieve template")
		}
		return webutil.Response(c, fiber.StatusBadRequest, "Nothing to update", nil)
	}
	if err := change.check(); err != nil {
		return err
	}

	answer := map[string]any{"id": templateID}
	if form {
		revision, err := h.templateQueries.UpdateTemplateContent(c.Context(), orgID, templateID, change.Name, change.Content, change.Revision)
		switch {
		case errors.Is(err, queries.ErrTemplateChanged):
			return webutil.NewError(fiber.StatusConflict, webutil.CodeTemplateChanged, "Somebody has just changed the template")
		case errors.Is(err, queries.ErrForeignPage):
			return webutil.Response(c, fiber.StatusBadRequest, "The content has a page that does not belong to the organization", nil)
		case err != nil:
			return queryFailure(c, err, "Template not found", "Failed to update template")
		}
		answer["revision"] = revision
	}
	// After the form: a refused form leaves the category as it was too.
	if categoryGiven {
		if err := h.templateQueries.SetTemplateCategory(c.Context(), orgID, templateID, change.Category); err != nil {
			return queryFailure(c, err, "Template not found", "Failed to update template")
		}
	}

	return webutil.Response(c, fiber.StatusOK, "template", answer)
}
