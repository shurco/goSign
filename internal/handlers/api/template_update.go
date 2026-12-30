package api

import (
	"encoding/json"
	"errors"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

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

	if patch == (queries.TemplateUpdatePatch{}) {
		if _, err := h.templateQueries.Template(c.Context(), authz.From(c).OrgID, templateID); err != nil {
			return queryFailure(c, err, "Template not found", "Failed to retrieve template")
		}
		return webutil.Response(c, fiber.StatusBadRequest, "Nothing to update", nil)
	}

	err = h.templateQueries.UpdateTemplatePatch(c.Context(), authz.From(c).OrgID, templateID, patch)
	if errors.Is(err, queries.ErrForeignAttachment) {
		return webutil.Response(c, fiber.StatusBadRequest, "The schema has a page that does not belong to the organization", nil)
	}
	if err != nil {
		return queryFailure(c, err, "Template not found", "Failed to update template")
	}

	return webutil.Response(c, fiber.StatusOK, "template", map[string]any{"id": templateID})
}
