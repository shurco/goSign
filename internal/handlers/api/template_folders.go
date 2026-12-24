package api

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// CreateFolder creates a new template folder
// @Summary Create template folder
// @Description Create a new folder for organizing templates
// @Tags templates
// @Accept json
// @Produce json
// @Param body body map[string]string true "Folder data (name, parent_id)"
// @Success 201 {object} models.TemplateFolder
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Router /v1/templates/folders [post]
func (h *TemplateHandler) CreateFolder(c fiber.Ctx) error {
	// Parse request body
	var req struct {
		Name     string  `json:"name" validate:"required"`
		ParentID *string `json:"parent_id,omitempty"`
	}
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if req.Name == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "name is required", nil)
	}

	// Create folder
	folder := &models.TemplateFolder{
		ID:        uuid.New().String(),
		Name:      req.Name,
		ParentID:  req.ParentID, // Will be ignored for now (column doesn't exist)
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	err := h.templateQueries.CreateTemplateFolder(c.Context(), authz.From(c).OrgID, folder)
	if err != nil {
		log.Error().Err(err).Msg("Failed to create template folder")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to create folder", nil)
	}

	return webutil.Response(c, fiber.StatusCreated, "folder", folder)
}

// GetFolders returns the template folders of the organization
// @Summary Get template folders
// @Description Get all folders for organizing templates
// @Tags templates
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Router /v1/templates/folders [get]
func (h *TemplateHandler) GetFolders(c fiber.Ctx) error {
	folders, err := h.templateQueries.GetTemplateFolders(c.Context(), authz.From(c).OrgID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get template folders")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get folders", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "folders", folders)
}

// UpdateFolder updates a template folder
// @Summary Update template folder
// @Description Update folder name
// @Tags templates
// @Accept json
// @Produce json
// @Param folder_id path string true "Folder ID"
// @Param body body map[string]string true "Folder data (name)"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/templates/folders/{folder_id} [put]
func (h *TemplateHandler) UpdateFolder(c fiber.Ctx) error {
	folderID, err := webutil.UUIDParam(c, "folder_id")
	if err != nil {
		return err
	}

	// Parse request body
	var req struct {
		Name string `json:"name" validate:"required"`
	}
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if req.Name == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "name is required", nil)
	}

	err = h.templateQueries.UpdateTemplateFolder(c.Context(), authz.From(c).OrgID, folderID, req.Name)
	if err != nil {
		return templateFailure(c, err, "Folder not found", "Failed to update folder")
	}

	return webutil.Response(c, fiber.StatusOK, "Folder updated", map[string]string{
		"folder_id": folderID,
	})
}

// DeleteFolder deletes a template folder
// @Summary Delete template folder
// @Description Delete folder and move templates to root
// @Tags templates
// @Param folder_id path string true "Folder ID"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/templates/folders/{folder_id} [delete]
func (h *TemplateHandler) DeleteFolder(c fiber.Ctx) error {
	folderID, err := webutil.UUIDParam(c, "folder_id")
	if err != nil {
		return err
	}

	err = h.templateQueries.DeleteTemplateFolder(c.Context(), authz.From(c).OrgID, folderID)
	if err != nil {
		return templateFailure(c, err, "Folder not found", "Failed to delete folder")
	}

	return webutil.Response(c, fiber.StatusOK, "Folder deleted", map[string]string{
		"folder_id": folderID,
	})
}

// MoveTemplate moves a template to a different folder
// @Summary Move template to folder
// @Description Move template to a different folder or root
// @Tags templates
// @Accept json
// @Produce json
// @Param template_id path string true "Template ID"
// @Param body body map[string]string true "Move data (folder_id)"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/templates/{template_id}/move [put]
func (h *TemplateHandler) MoveTemplate(c fiber.Ctx) error {
	templateID, err := webutil.UUIDParam(c, "template_id")
	if err != nil {
		return err
	}

	// Parse request body
	var req struct {
		FolderID string `json:"folder_id,omitempty"` // Empty string means move to root
	}
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	err = h.templateQueries.MoveTemplateToFolder(c.Context(), authz.From(c).OrgID, templateID, req.FolderID)
	if err != nil {
		return templateFailure(c, err, "Template or folder not found", "Failed to move template")
	}

	return webutil.Response(c, fiber.StatusOK, "Template moved", map[string]string{
		"template_id": templateID,
		"folder_id":   req.FolderID,
	})
}
