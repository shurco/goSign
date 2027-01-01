package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/pdfimport"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// importTimeLimit is for one upload, with the wait for those before it. The context of Fiber never ends, and the
// answer has to come before nginx gives up after 300 seconds: see docker/nginx/default.conf.template.
const importTimeLimit = 280 * time.Second

// AttachFileToTemplate sets the pages of a template from a PDF file, or adds them behind its pages.
//
// @Summary Attach file to template
// @Description Sets the pages of the template from a PDF file, with append=true adds them behind its pages. The fields of a PDF form become fields of the first signer, and the tags in the text (docs/TEXT_TAGS.md) fields of the signers that they name. 422 with a code pdf_* if the file cannot be used
// @Tags Templates
// @Accept multipart/form-data
// @Produce json
// @Param template_id path string true "Template ID"
// @Param file formData file true "PDF file, at most 50 MB"
// @Param append formData bool false "Add the pages behind those of the template"
// @Success 200 {object} answeredTemplate "with warnings: links_removed, fonts_not_embedded, fields_not_imported, tags_covered; import counts the fields and lists the wrong tags"
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 422 {object} map[string]any
// @Failure 503 {object} map[string]any "rate_limited: the server is busy with other files, Retry-After has the seconds to wait"
// @Router /v1/templates/{template_id}/from-file [post]
func (h *TemplateHandler) AttachFileToTemplate(c fiber.Ctx) error {
	templateID, err := webutil.UUIDParam(c, "template_id")
	if err != nil {
		return err
	}
	file, err := uploadedPDF(c)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(c.Context(), importTimeLimit)
	defer cancel()
	report, err := h.importer.Import(ctx, authz.From(c).OrgID, templateID, file, c.FormValue("append") == "true")
	if err != nil {
		return importFailure(c, err)
	}
	return h.answer(c, fiber.StatusOK, templateID, report)
}

// CreateFromType creates a template from a PDF file.
// @Summary Create template from file
// @Description Creates a template with the pages of a PDF file and the fields of its PDF form and its tags (docs/TEXT_TAGS.md). 422 with a code pdf_* if the file cannot be used
// @Tags Templates
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "PDF file, at most 50 MB"
// @Param name formData string true "Name of the template"
// @Param description formData string false "Description"
// @Param category formData string false "Category"
// @Param settings formData string false "Settings as JSON"
// @Success 201 {object} answeredTemplate "with warnings: links_removed, fonts_not_embedded, fields_not_imported, tags_covered; import counts the fields and lists the wrong tags"
// @Failure 400 {object} map[string]any
// @Failure 422 {object} map[string]any
// @Failure 503 {object} map[string]any "rate_limited: the server is busy with other files, Retry-After has the seconds to wait"
// @Router /v1/templates/from-file [post]
func (h *TemplateHandler) CreateFromType(c fiber.Ctx) error {
	file, err := uploadedPDF(c)
	if err != nil {
		return err
	}
	template, err := templateFromForm(c)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(c.Context(), importTimeLimit)
	defer cancel()
	report, err := h.importer.Create(ctx, authz.From(c).OrgID, template, file)
	if err != nil {
		return importFailure(c, err)
	}
	return h.answer(c, fiber.StatusCreated, template.ID, report)
}

// addedPages are pages that wait for the next save of their template.
type addedPages struct {
	Pages  []docform.Page  `json:"pages"`
	Fields []docform.Field `json:"fields"` // of the PDF form and the tags, without a signer
	// FieldSigners has for the id of a field the signer= of its tag: a name, or a number from 1. A field
	// without an entry is for the first signer.
	FieldSigners map[string]string `json:"field_signers,omitempty"`
	Documents    []models.Document `json:"documents"`          // the pictures of the pages
	Warnings     []string          `json:"warnings,omitempty"` // links_removed, fonts_not_embedded, fields_not_imported, tags_covered
	Import       pdfimport.Summary `json:"import,omitzero"`
}

// AddPages stores the pages of a PDF file for a template.
//
// @Summary Upload pages for a template
// @Description Stores the pages of a PDF file and returns them with their pictures and the fields of its PDF form and its tags (docs/TEXT_TAGS.md). The template does not change: PUT /v1/templates/{id} with these pages and fields in content adds them, each field with the role_id of a signer. 422 with a code pdf_* if the file cannot be used
// @Tags Templates
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "Template ID"
// @Param file formData file true "PDF file, at most 50 MB"
// @Success 200 {object} addedPages
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 422 {object} map[string]any
// @Failure 503 {object} map[string]any "rate_limited: the server is busy with other files, Retry-After has the seconds to wait"
// @Router /v1/templates/{id}/pages [post]
func (h *TemplateHandler) AddPages(c fiber.Ctx) error {
	templateID, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	file, err := uploadedPDF(c)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(c.Context(), importTimeLimit)
	defer cancel()
	orgID := authz.From(c).OrgID
	pages, fields, report, err := h.importer.AddPages(ctx, orgID, templateID, file)
	if err != nil {
		return importFailure(c, err)
	}

	ids := make([]string, len(pages))
	for i, page := range pages {
		ids[i] = page.FileID
	}
	documents, err := queries.NewFileQueries(h.templateQueries.Pool).PageDocuments(c.Context(), orgID, ids)
	if err != nil {
		return queryFailure(c, err, "Template not found", "Failed to retrieve the pages")
	}
	h.store.Address(documents)
	return webutil.Response(c, fiber.StatusOK, "pages", addedPages{
		Pages: pages, Fields: fields.Fields, FieldSigners: fields.Signers, Documents: documents,
		Warnings: report.Warnings, Import: report.Summary,
	})
}

// uploadedPDF is the file of the form. The importer reads it and checks what it is.
func uploadedPDF(c fiber.Ctx) (pdfimport.Upload, error) {
	header, err := c.FormFile("file")
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "Send the PDF file as the form field file")
	}
	return func() ([]byte, error) { return readFormFile(header) }, nil
}

// importFailure answers for a missing template and for a server that had no time for the file. The error
// handler knows the rest: a refusal of the file has its code.
func importFailure(c fiber.Ctx, err error) error {
	if errors.Is(err, pdfimport.ErrBusy) || errors.Is(err, context.DeadlineExceeded) {
		c.Set(fiber.HeaderRetryAfter, "60")
		return pdfimport.ErrBusy
	}
	if isNotFound(err) {
		return webutil.Response(c, fiber.StatusNotFound, "Template not found", nil)
	}
	return err
}

// newTemplate is what the form says about a new template.
type newTemplate struct {
	Name        string `validate:"required,max=255"`
	Description string
	Category    string `validate:"max=100"`
}

// templateFromForm is the new template of the form, without its pages.
func templateFromForm(c fiber.Ctx) (*models.Template, error) {
	form := newTemplate{Name: c.FormValue("name"), Description: c.FormValue("description"), Category: c.FormValue("category")}
	settings := c.FormValue("settings")
	// The middleware does not look into forms.
	for _, text := range []string{form.Name, form.Description, form.Category, settings} {
		if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			return nil, fiber.NewError(fiber.StatusBadRequest, "The form has a zero byte or broken UTF-8")
		}
	}
	if err := webutil.ValidateStruct(form); err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	now := time.Now()
	template := &models.Template{
		ID: uuid.NewV4().String(), Slug: uuid.NewV4().String(), Source: "pdf",
		Name: form.Name, Description: form.Description, Category: form.Category,
		Settings: &models.TemplateSettings{}, CreatedAt: now, UpdatedAt: now,
	}
	if settings != "" {
		template.Settings.ExpirationDays = 30
		if err := json.Unmarshal([]byte(settings), template.Settings); err != nil {
			return nil, fiber.NewError(fiber.StatusBadRequest, "The settings are not JSON")
		}
	}
	return template, nil
}
