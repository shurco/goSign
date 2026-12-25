package api

import (
	"bytes"
	"io"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/pkg/appdir"
	"github.com/shurco/gosign/pkg/storage"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// UpdateStorageRequest request body for updating storage settings
type UpdateStorageRequest struct {
	Provider        string `json:"provider" validate:"required,oneof=local s3 gcs azure"`
	Bucket          string `json:"bucket,omitempty"`
	Region          string `json:"region,omitempty"`
	BasePath        string `json:"base_path,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
	AccessKeyID     string `json:"access_key_id,omitempty"`
	SecretAccessKey string `json:"secret_access_key,omitempty"`
}

// UpdateStorage updates storage settings (global settings in DB)
// @Summary Update storage settings
// @Description Updates storage configuration (local, S3, GCS, Azure) - global settings
// @Tags settings
// @Accept json
// @Produce json
// @Param body body UpdateStorageRequest true "Storage settings"
// @Success 200 {object} map[string]any
// @Router /v1/server/settings/storage [put]
func (h *SettingsHandler) UpdateStorage(c fiber.Ctx) error {
	var req UpdateStorageRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	if h.settingQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Settings queries not initialized", nil)
	}

	// Get current storage settings
	currentSettings, err := h.settingQueries.GetGlobalSetting(c.Context(), "storage")
	if err != nil {
		currentSettings = make(map[string]any)
	}

	// Update settings (local storage uses fixed path ./lc_uploads, base_path not stored)
	currentSettings["provider"] = req.Provider
	if req.Bucket != "" {
		currentSettings["bucket"] = req.Bucket
	}
	if req.Region != "" {
		currentSettings["region"] = req.Region
	}
	if req.Endpoint != "" {
		currentSettings["endpoint"] = req.Endpoint
	}
	if req.AccessKeyID != "" {
		currentSettings["access_key_id"] = req.AccessKeyID
	}
	if req.SecretAccessKey != "" {
		currentSettings["secret_access_key"] = req.SecretAccessKey
	}

	// Save to database
	if err := h.settingQueries.UpdateGlobalSetting(c.Context(), "storage", currentSettings, "storage"); err != nil {
		log.Error().Err(err).Msg("Failed to save storage settings to database")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to save settings", nil)
	}

	log.Info().Str("provider", req.Provider).Msg("Storage settings updated in database")

	return webutil.Response(c, fiber.StatusOK, "storage_settings", map[string]any{
		"status": "updated",
	})
}

// TestStorageRequest request body for testing storage
type TestStorageRequest struct {
	Provider        string `json:"provider" validate:"required,oneof=local s3"`
	Bucket          string `json:"bucket,omitempty"`
	Region          string `json:"region,omitempty"`
	BasePath        string `json:"base_path,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
	AccessKeyID     string `json:"access_key_id,omitempty"`
	SecretAccessKey string `json:"secret_access_key,omitempty"`
}

// TestStorage tests storage configuration
// @Summary Test storage settings
// @Description Tests storage configuration by creating, reading, and deleting a test file
// @Tags settings
// @Accept json
// @Produce json
// @Param body body TestStorageRequest true "Storage settings to test"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Router /v1/server/settings/storage/test [post]
func (h *SettingsHandler) TestStorage(c fiber.Ctx) error {
	var req TestStorageRequest
	if err := c.Bind().JSON(&req); err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid request body", nil)
	}

	// Create storage configuration (local uses fixed ./lc_uploads)
	var storageConfig storage.Config
	switch req.Provider {
	case "local":
		storageConfig = storage.Config{
			Provider: "local",
			BasePath: appdir.LcUploads(),
		}
	case "s3":
		if req.Bucket == "" || req.Region == "" {
			return webutil.Response(c, fiber.StatusBadRequest, "bucket and region are required for S3", nil)
		}
		options := make(map[string]string)
		if req.AccessKeyID != "" {
			options["access_key_id"] = req.AccessKeyID
		}
		if req.SecretAccessKey != "" {
			options["secret_access_key"] = req.SecretAccessKey
		}
		storageConfig = storage.Config{
			Provider: "s3",
			Bucket:   req.Bucket,
			Region:   req.Region,
			Endpoint: req.Endpoint,
			Options:  options,
		}
	default:
		return webutil.Response(c, fiber.StatusBadRequest, "unsupported storage provider", nil)
	}

	// Create storage instance
	ctx := c.Context()
	storageInstance, err := storage.NewStorage(ctx, storageConfig)
	if err != nil {
		log.Error().Err(err).Str("provider", req.Provider).Msg("Failed to create storage")
		return webutil.Response(c, fiber.StatusBadRequest, "Failed to create storage", map[string]any{
			"error": err.Error(),
		})
	}

	// Test file
	testKey := "test/goSign-test-file.txt"
	testContent := []byte("This is a test file from goSign")

	// 1. Upload test file
	metadata := &storage.BlobMetadata{
		ContentType: "text/plain",
		Size:        int64(len(testContent)),
	}
	if err := storageInstance.Upload(ctx, testKey, bytes.NewReader(testContent), metadata); err != nil {
		log.Error().Err(err).Msg("Failed to upload test file")
		return webutil.Response(c, fiber.StatusBadRequest, "Failed to write test file", map[string]any{
			"error": err.Error(),
		})
	}

	// 2. Download test file
	reader, err := storageInstance.Download(ctx, testKey)
	if err != nil {
		log.Error().Err(err).Msg("Failed to download test file")
		// Try to cleanup
		_ = storageInstance.Delete(ctx, testKey)
		return webutil.Response(c, fiber.StatusBadRequest, "Failed to read test file", map[string]any{
			"error": err.Error(),
		})
	}
	defer reader.Close()

	retrievedContent, err := io.ReadAll(reader)
	if err != nil {
		log.Error().Err(err).Msg("Failed to read test file content")
		_ = storageInstance.Delete(ctx, testKey)
		return webutil.Response(c, fiber.StatusBadRequest, "Failed to read test file content", map[string]any{
			"error": err.Error(),
		})
	}

	// Verify content
	if string(retrievedContent) != string(testContent) {
		log.Error().Msg("Test file content mismatch")
		_ = storageInstance.Delete(ctx, testKey)
		return webutil.Response(c, fiber.StatusBadRequest, "Test file content mismatch", nil)
	}

	// 3. Delete test file
	if err := storageInstance.Delete(ctx, testKey); err != nil {
		log.Error().Err(err).Msg("Failed to delete test file")
		return webutil.Response(c, fiber.StatusBadRequest, "Failed to delete test file", map[string]any{
			"error": err.Error(),
		})
	}

	log.Info().Str("provider", req.Provider).Msg("Storage test passed")

	return webutil.Response(c, fiber.StatusOK, "test_storage", map[string]any{
		"status":  "success",
		"message": "Storage test passed: file created, read, and deleted successfully",
	})
}
