package api

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/signintech/gopdf"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/appdir"
	"github.com/shurco/gosign/pkg/pdf"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// CreateFromTypeRequest request body for creating template from file
type CreateFromTypeRequest struct {
	Name        string         `json:"name" validate:"required"`
	Type        string         `json:"type" validate:"required,oneof=pdf html docx"`
	FileBase64  string         `json:"file_base64,omitempty"`
	FileURL     string         `json:"file_url,omitempty"`
	Description string         `json:"description,omitempty"`
	Category    *string        `json:"category,omitempty"`
	Settings    map[string]any `json:"settings,omitempty"`
}

// AttachFileToTemplateRequest request body for attaching a file to an existing template
type AttachFileToTemplateRequest struct {
	Type       string `json:"type" validate:"required,oneof=pdf"`
	FileBase64 string `json:"file_base64" validate:"required"`
	Append     bool   `json:"append,omitempty"`
}

// AttachFileToTemplate attaches a file to an existing template (e.g., import PDF pages).
// Intended for:
// - "empty template" flow (append=false): set initial pages
// - "add pages" flow (append=true): append new pages to existing schema
//
// @Summary Attach file to template
// @Description Attaches a PDF file to an existing template and updates its schema/documents
// @Tags templates
// @Accept json
// @Produce json
// @Param template_id path string true "Template ID"
// @Param body body AttachFileToTemplateRequest true "Attach file request"
// @Success 200 {object} models.Template
// @Failure 400 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /api/templates/{template_id}/from-file [post]
func (h *TemplateHandler) AttachFileToTemplate(c fiber.Ctx) error {
	templateID := c.Params("template_id")
	if templateID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "template_id is required", nil)
	}

	var req AttachFileToTemplateRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if req.Type == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "type is required", nil)
	}
	if req.Type != "pdf" {
		return webutil.Response(c, fiber.StatusBadRequest, "Unsupported file type", nil)
	}
	if req.FileBase64 == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "file_base64 is required", nil)
	}

	// Decode file
	fileData, err := base64.StdEncoding.DecodeString(req.FileBase64)
	if err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid base64 data", nil)
	}
	if len(fileData) == 0 {
		return webutil.Response(c, fiber.StatusBadRequest, "file data is empty", nil)
	}

	// Ensure template exists (and get current name)
	existing, err := h.repository.Get(templateID)
	if err != nil || existing == nil {
		return webutil.Response(c, fiber.StatusNotFound, "Template not found", nil)
	}

	// Determine base schema (append mode keeps existing pages)
	var baseSchema []models.Schema
	if req.Append {
		// Make a copy to avoid mutating the original slice reference
		baseSchema = append([]models.Schema{}, existing.Schema...)
	}

	// Save PDF pages + previews and update schema
	if err := h.savePDFToStorageWithBaseSchema(c.Context(), templateID, fileData, baseSchema); err != nil {
		log.Error().Err(err).Str("template_id", templateID).Msg("Failed to attach PDF to template")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to attach file to template", map[string]any{
			"error": err.Error(),
		})
	}

	// Return updated template with documents populated
	updated, err := h.templateQueries.Template(c.Context(), templateID)
	if err != nil {
		log.Error().Err(err).Str("template_id", templateID).Msg("Failed to load updated template after attach")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to load updated template", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "template", updated)
}

// CreateFromType creates template from file of specific type
// @Summary Create template from file
// @Description Creates a template from PDF, HTML, or DOCX file
// @Tags templates
// @Accept json
// @Produce json
// @Param body body CreateFromTypeRequest true "Create from type request"
// @Success 201 {object} models.Template
// @Failure 400 {object} map[string]any
// @Router /api/templates/from-file [post]
func (h *TemplateHandler) CreateFromType(c fiber.Ctx) error {
	var req CreateFromTypeRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if req.Name == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "name is required", nil)
	}

	if req.Type == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "type is required", nil)
	}

	if req.FileBase64 == "" && req.FileURL == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "file_base64 or file_url is required", nil)
	}

	// Decode file if base64
	var fileData []byte
	var err error
	if req.FileBase64 != "" {
		fileData, err = base64.StdEncoding.DecodeString(req.FileBase64)
		if err != nil {
			return webutil.Response(c, fiber.StatusBadRequest, "Invalid base64 data", nil)
		}
	} else {
		// TODO: Implement download from URL
		return webutil.Response(c, fiber.StatusBadRequest, "file_url not yet supported", nil)
	}

	// Process based on type
	var template *models.Template
	var pdfFileData []byte // Keep file data for saving to storage after template creation
	switch req.Type {
	case "pdf":
		pdfFileData = fileData // Save file data for later
		template, err = h.processPDF(req.Name, req.Description, fileData, req.Settings, authz.From(c).OrgID, req.Category)
		if err != nil {
			log.Error().Err(err).Msg("Failed to process PDF")
			return webutil.Response(c, fiber.StatusInternalServerError, "Failed to process PDF", map[string]any{
				"error": err.Error(),
			})
		}
	case "html", "docx":
		return webutil.Response(c, fiber.StatusNotImplemented, fmt.Sprintf("%s conversion not yet supported", req.Type), nil)
	default:
		return webutil.Response(c, fiber.StatusBadRequest, "Unsupported file type", nil)
	}

	// Save template using templateQueries (repository.Create is not implemented)
	if err := h.templateQueries.CreateTemplate(c.Context(), template); err != nil {
		log.Error().Err(err).Msg("Failed to create template from file")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to create template from file", nil)
	}

	// Save PDF file to storage and create database records (now that we have template ID)
	if req.Type == "pdf" && len(pdfFileData) > 0 {
		if err := h.savePDFToStorage(c.Context(), template.ID, pdfFileData); err != nil {
			log.Error().Err(err).Str("template_id", template.ID).Msg("Failed to save PDF to storage")
			return webutil.Response(c, fiber.StatusInternalServerError, "Failed to save PDF to storage", map[string]any{
				"error": err.Error(),
			})
		}
	}

	return webutil.Response(c, fiber.StatusCreated, "template", template)
}

// processPDF processes a PDF file and creates a template from it.
// It extracts form fields from the PDF, converts them to template fields,
// and creates a template structure. The actual file storage and page extraction
// are handled separately in savePDFToStorage after the template is created.
func (h *TemplateHandler) processPDF(name, description string, fileData []byte, settings map[string]any, organizationID string, category *string) (*models.Template, error) {
	// Save PDF to temporary location
	tmpDir := os.TempDir()
	tmpFile := filepath.Join(tmpDir, fmt.Sprintf("template_%d.pdf", time.Now().UnixNano()))
	defer os.Remove(tmpFile)

	if err := os.WriteFile(tmpFile, fileData, 0644); err != nil {
		return nil, fmt.Errorf("failed to write temp file: %w", err)
	}

	// 1. Extract form fields (if any)
	// Note: Page extraction and preview generation are done in savePDFToStorage
	// after template is created, so we have the template ID for storage_attachment
	formFieldsResult, err := pdf.ExtractFormFields(pdf.ExtractFormFieldsInput{
		PDFPath: tmpFile,
	})
	if err != nil {
		log.Warn().Err(err).Msg("Failed to extract form fields, continuing without them")
	}

	// 4. Build documents array - will be populated after template is created and file is saved to storage
	// Documents will be saved in savePDFToStorage function
	documents := []models.Document{}
	schema := []models.Schema{}

	// 6. Build fields array from extracted form fields
	fields := []models.Field{} // Initialize as empty slice, not nil
	if formFieldsResult != nil && len(formFieldsResult.Fields) > 0 {
		for _, ff := range formFieldsResult.Fields {
			// Convert string type to FieldType
			fieldType := models.FieldTypeText
			switch ff.Type {
			case "checkbox":
				fieldType = models.FieldTypeCheckbox
			case "radio":
				fieldType = models.FieldTypeRadio
			case "select":
				fieldType = models.FieldTypeSelect
			}

			field := models.Field{
				ID:       uuid.New().String(),
				Name:     ff.Name,
				Type:     fieldType,
				Required: ff.Required,
			}
			fields = append(fields, field)
		}
	}

	// 7. Create template
	template := &models.Template{
		ID:             uuid.New().String(),
		Slug:           uuid.New().String(), // Generate unique slug
		OrganizationID: organizationID,
		Name:           name,
		Description:    description,
		Source:         "pdf", // Source is PDF file upload
		Documents:      documents,
		Fields:         fields,
		Submitters:     []models.Submitter{}, // Empty, will be added by user
		Schema:         schema,
		Settings:       &models.TemplateSettings{}, // Initialize with default settings
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	// Set category if provided
	if category != nil && *category != "" {
		template.Category = *category
	}

	// Override settings if provided
	if settings != nil {
		expirationDays := 30 // default
		if days, ok := settings["expiration_days"].(float64); ok {
			expirationDays = int(days)
		} else if days, ok := settings["expiration_days"].(int); ok {
			expirationDays = days
		}

		template.Settings = &models.TemplateSettings{
			EmbeddingEnabled: settings["embedding_enabled"] == true,
			WebhookEnabled:   settings["webhook_enabled"] == true,
			ReminderEnabled:  settings["reminder_enabled"] == true,
			ExpirationDays:   expirationDays,
		}
	}

	return template, nil
}

// savePDFToStorage splits a PDF into individual pages and saves each page to the lc_pages directory.
// For each page, it creates:
// - lc_pages/{attachment_id}/0.pdf - the PDF page file
// - lc_pages/{attachment_id}/0.jpg - the full preview image
// - lc_pages/{attachment_id}/p/0.jpg - the thumbnail preview image
// It also creates storage_attachment and storage_blob records in the database.
func (h *TemplateHandler) savePDFToStorage(ctx context.Context, templateID string, fileData []byte) error {
	return h.savePDFToStorageWithBaseSchema(ctx, templateID, fileData, nil)
}

// savePDFToStorageWithBaseSchema stores pages and sets schema to baseSchema + newPagesSchema.
// If baseSchema is empty/nil, it behaves like "replace schema" for initial upload.
func (h *TemplateHandler) savePDFToStorageWithBaseSchema(
	ctx context.Context,
	templateID string,
	fileData []byte,
	baseSchema []models.Schema,
) error {
	newSchemaItems, err := h.storePDFPagesToStorage(ctx, templateID, fileData)
	if err != nil {
		return err
	}

	combined := append([]models.Schema{}, baseSchema...)
	combined = append(combined, newSchemaItems...)

	if err := h.templateQueries.UpdateTemplateSchema(ctx, templateID, combined); err != nil {
		return fmt.Errorf("failed to update template schema: %w", err)
	}

	return nil
}

// storePDFPagesToStorage splits the PDF into pages, writes them to lc_pages, creates storage records,
// and returns schema items for the newly-added pages (does NOT update template.schema).
func (h *TemplateHandler) storePDFPagesToStorage(ctx context.Context, templateID string, fileData []byte) ([]models.Schema, error) {
	// Save PDF to temporary location
	tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("template_%s_%d.pdf", templateID, time.Now().UnixNano()))
	defer os.Remove(tmpFile)

	if err := os.WriteFile(tmpFile, fileData, 0644); err != nil {
		return nil, fmt.Errorf("failed to write temp file: %w", err)
	}

	// Ensure lc_pages directory exists (next to executable, same as app.go)
	lcPagesDir := appdir.LcPages()
	if err := os.MkdirAll(lcPagesDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create lc_pages directory: %w", err)
	}

	var schema []models.Schema

	// Get page count first
	pageResult, err := pdf.ExtractPages(pdf.ExtractPagesInput{PDFPath: tmpFile})
	if err != nil {
		return nil, fmt.Errorf("failed to extract page count: %w", err)
	}
	pageCount := pageResult.PageCount
	if pageCount == 0 {
		return nil, fmt.Errorf("PDF has no pages")
	}

	// Extract all pages to temporary directory using gopdf
	tmpPagesDir := filepath.Join(os.TempDir(), fmt.Sprintf("pages_%s_%d", templateID, time.Now().UnixNano()))
	defer os.RemoveAll(tmpPagesDir)
	if err := os.MkdirAll(tmpPagesDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create temp pages dir: %w", err)
	}

	// Extract each page as a separate PDF file using gopdf
	for pageNum := 1; pageNum <= pageCount; pageNum++ {
		// Create new PDF for this single page
		pagePdf := gopdf.GoPdf{}
		pagePdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
		pagePdf.AddPage()

		// Import the specific page from source PDF
		tpl := pagePdf.ImportPage(tmpFile, pageNum, "/MediaBox")
		pagePdf.UseImportedTemplate(tpl, 0, 0, 0, 0)

		// Save to temporary file
		pageFileName := fmt.Sprintf("page_%d.pdf", pageNum)
		pageFilePath := filepath.Join(tmpPagesDir, pageFileName)
		if err := pagePdf.WritePdf(pageFilePath); err != nil {
			log.Error().Err(err).Int("page", pageNum).Msg("Failed to extract page")
			return nil, fmt.Errorf("failed to extract page %d: %w", pageNum, err)
		}
	}

	// Preview images will be generated per-page from extracted PDFs
	previewDir := filepath.Join(os.TempDir(), fmt.Sprintf("previews_%s_%d", templateID, time.Now().UnixNano()))
	defer os.RemoveAll(previewDir)
	if err := os.MkdirAll(previewDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create preview dir: %w", err)
	}

	// Process each extracted page
	for pageNum := 1; pageNum <= pageCount; pageNum++ {
		attachmentID := uuid.New().String()
		pageDir := filepath.Join(lcPagesDir, attachmentID)
		if err := os.MkdirAll(pageDir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create page directory: %w", err)
		}

		// Use extracted page PDF file
		extractedPagePath := filepath.Join(tmpPagesDir, fmt.Sprintf("page_%d.pdf", pageNum))

		// Copy extracted page to lc_pages/{attachment_id}/0.pdf
		pageData, err := os.ReadFile(extractedPagePath)
		if err != nil {
			return nil, fmt.Errorf("failed to read extracted page: %w", err)
		}

		pagePDFPath := filepath.Join(pageDir, "0.pdf")
		if err := os.WriteFile(pagePDFPath, pageData, 0644); err != nil {
			absPath, _ := filepath.Abs(pagePDFPath)
			log.Error().Err(err).Str("path", pagePDFPath).Str("abs_path", absPath).Msg("Failed to save page PDF")
			return nil, fmt.Errorf("failed to save page PDF to %s: %w", pagePDFPath, err)
		}

		// Generate preview image for this page from extracted PDF
		previewImagePath := filepath.Join(previewDir, fmt.Sprintf("%d.jpg", pageNum-1))
		var previewBlobID string

		// Generate preview from extracted page PDF
		if err := h.generatePagePreview(extractedPagePath, previewImagePath); err != nil {
			log.Warn().Err(err).Str("page_pdf", extractedPagePath).Int("page", pageNum).Msg("Failed to generate preview, continuing without preview")
		}

		if previewData, err := os.ReadFile(previewImagePath); err == nil {
			// Save full preview as 0.jpg
			previewPath := filepath.Join(pageDir, "0.jpg")
			if err := os.WriteFile(previewPath, previewData, 0644); err == nil {
				// Create storage_blob for preview
				previewBlobID = uuid.New().String()
				previewMetadata := map[string]any{"width": 1400, "height": 1980, "analyzed": true, "identified": true}
				if err := h.templateQueries.CreateStorageBlob(ctx, previewBlobID, "0.jpg", "image/jpeg", int64(len(previewData)), previewMetadata); err != nil {
					log.Warn().Err(err).Int("page", pageNum).Msg("Failed to create preview blob")
				}

				// Create small preview in p/ folder (thumbnail)
				pDir := filepath.Join(pageDir, "p")
				if err := os.MkdirAll(pDir, 0755); err == nil {
					thumbnailPath := filepath.Join(pDir, "0.jpg")
					if thumbnailData, err := createThumbnail(previewData); err == nil {
						_ = os.WriteFile(thumbnailPath, thumbnailData, 0644)
					}
				}
			}
		}

		// Create storage_attachment using preview blob (as in existing template)
		if previewBlobID != "" {
			if err := h.templateQueries.CreateStorageAttachment(ctx, attachmentID, previewBlobID, "Template", templateID, "documents", "disk"); err != nil {
				return nil, fmt.Errorf("failed to create storage_attachment: %w", err)
			}
		}

		// Add to schema
		schema = append(schema, models.Schema{
			AttachmentID: attachmentID,
			Name:         fmt.Sprintf("page_%d", pageNum),
		})
	}

	return schema, nil
}
