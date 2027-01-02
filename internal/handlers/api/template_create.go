package api

import (
	"cmp"
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/idempotency"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/pdfimport"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// CreateTemplateRequest request body for creating a template
type CreateTemplateRequest struct {
	Name     string  `json:"name" validate:"required,max=255"`
	Category *string `json:"category,omitempty" validate:"omitempty,max=100"`
	// Files give the template its pages. Without them it has none.
	Files []requestFile `json:"files,omitempty"`
	// Import says what of the files becomes fields.
	Import importRequest `json:"import,omitzero"`
}

// readTemplate reads the request, which is JSON or a form, and the files that it brings.
func readTemplate(c fiber.Ctx) (request CreateTemplateRequest, uploads []pdfimport.Upload, err error) {
	if len(c.Request().Header.MultipartFormBoundary()) > 0 {
		uploads, err = readForm(c, &request, &request.Files)
		return request, uploads, err
	}
	if err := checkDocumentBody(c.Body()); err != nil {
		return request, nil, err
	}
	if err := webutil.BindJSON(c, &request); err != nil {
		return request, nil, err
	}
	uploads, err = contentUploads(request.Files)
	return request, uploads, err
}

// Create creates a template
// @Summary Create template
// @Description Creates a template. With PDF files (files[].content_base64, or multipart with parts file and the JSON in data) it has their pages, in the order of the files, and the fields of their PDF forms and of the tags in their text (see docs/TEXT_TAGS.md; import turns either off), 422 with a code pdf_* if a file cannot be used, and 422 tags_invalid with data.problems for a wrong tag. Without files it has no pages: they come from /v1/templates/{id}/pages or /v1/templates/{id}/from-file
// @Tags Templates
// @Accept json,mpfd
// @Produce json
// @Param Idempotency-Key header string false "Repeating the request with the same key and body within 24 hours returns the first answer, with the header Idempotency-Replayed"
// @Param body body CreateTemplateRequest true "Create template request"
// @Success 201 {object} answeredTemplate "with warnings: links_removed, fonts_not_embedded, fields_not_imported, tags_covered"
// @Failure 400 {object} map[string]any
// @Failure 409 {object} map[string]any "idempotency_in_progress: the first request with this Idempotency-Key still runs"
// @Failure 413 {object} map[string]any "The request without its files is larger than 4 MB"
// @Failure 422 {object} map[string]any "pdf_*: a file cannot be used. tags_invalid: data.problems has the wrong tags. idempotency_key_reused: the Idempotency-Key belongs to another request"
// @Failure 503 {object} map[string]any "rate_limited: the server is busy with other files, Retry-After has the seconds to wait"
// @Router /v1/templates [post]
func (h *TemplateHandler) Create(c fiber.Ctx) error {
	req, uploads, err := readTemplate(c)
	if err != nil {
		return err
	}

	// Create empty template with all required fields
	template := &models.Template{
		ID:        cmp.Or(idempotency.ResourceID(c), uuid.New().String()),
		Slug:      uuid.New().String(),
		Name:      req.Name,
		Source:    "web",                      // Required field - source of template creation
		Settings:  &models.TemplateSettings{}, // Required field - initialize with default settings
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	// Set category if provided
	if req.Category != nil && *req.Category != "" {
		template.Category = *req.Category
	}

	if len(uploads) > 0 {
		return h.createFromFiles(c, req, template, uploads)
	}

	content := docform.Form{Version: docform.Version}
	if err := h.templateQueries.CreateTemplate(c.Context(), authz.From(c).OrgID, template, content); err != nil {
		log.Error().Err(err).Msg("Failed to create empty template")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to create template", nil)
	}

	return h.answer(c, fiber.StatusCreated, template.ID, pdfimport.Report{})
}

// createFromFiles stores a new template whose pages are those of the files. The ids of the stored files
// follow from the id of the template, so a retry after a crash writes no second set of them.
func (h *TemplateHandler) createFromFiles(c fiber.Ctx, req CreateTemplateRequest, template *models.Template, uploads []pdfimport.Upload) error {
	orgID := authz.From(c).OrgID
	template.Source = "pdf"

	ctx, cancel := context.WithTimeout(c.Context(), importTimeLimit)
	defer cancel()
	options := req.Import.options()
	options.Strict = true
	report, err := h.importer.Pages(ctx, orgID, "template/"+template.ID, uploads, options, docform.MaxFields,
		func(tx pgx.Tx) (bool, error) {
			return h.templateQueries.ReserveTemplate(ctx, orgID, tx, template.ID)
		},
		func(tx pgx.Tx, pages []docform.Page, fields pdfimport.Imported) error {
			content := docform.Form{Version: docform.Version, Pages: pages}
			fields.Assign(&content)
			return h.templateQueries.InsertTemplate(ctx, orgID, tx, template, content)
		})
	if err != nil {
		return importFailure(c, err)
	}
	return h.answer(c, fiber.StatusCreated, template.ID, report)
}
