package api

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/pkg/storage"
	"github.com/shurco/gosign/pkg/utils"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// storageCheckTimeout is how long the administrator waits for the answer of the storage.
const storageCheckTimeout = 30 * time.Second

var errStorageSecret = webutil.NewError(fiber.StatusBadRequest, webutil.CodeStorageSecretRequired,
	"Enter the access key and the secret: the saved secret is only for the saved address and access key")

// UpdateStorageRequest request body for updating storage settings
type UpdateStorageRequest struct {
	Provider        string  `json:"provider" validate:"required,oneof=local s3 gcs azure"`
	Bucket          string  `json:"bucket,omitempty"`
	Region          string  `json:"region,omitempty"`
	Endpoint        *string `json:"endpoint,omitempty" validate:"omitempty,len=0|http_url"` // empty: AWS
	AccessKeyID     string  `json:"access_key_id,omitempty"`
	SecretAccessKey string  `json:"secret_access_key,omitempty"`
}

// UpdateStorage updates storage settings (global settings in DB)
// @Summary Update storage settings
// @Description Updates storage configuration (local, S3, GCS, Azure) - global settings. A field that is missing keeps its value. 400 storage_secret_required if the address or the access key changes without a new secret
// @Tags settings
// @Accept json
// @Produce json
// @Param body body UpdateStorageRequest true "Storage settings"
// @Success 200 {object} map[string]any
// @Router /v1/server/settings/storage [put]
func (h *SettingsHandler) UpdateStorage(c fiber.Ctx) error {
	var req UpdateStorageRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	if h.settingQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Settings queries not initialized", nil)
	}

	var endpoint string
	if req.Endpoint != nil {
		endpoint = storageAddress(*req.Endpoint)
	}
	if err := storage.CheckAddress(req.Region, endpoint); err != nil {
		return webutil.NewError(fiber.StatusBadRequest, webutil.CodeValidationFailed, err.Error())
	}

	// Only what the request has: the other fields stay
	patch := map[string]any{"provider": req.Provider}
	if req.Bucket != "" {
		patch["bucket"] = req.Bucket
	}
	if req.Region != "" {
		patch["region"] = req.Region
	}
	if req.Endpoint != nil {
		patch["endpoint"] = endpoint
	}
	if req.AccessKeyID = strings.TrimSpace(req.AccessKeyID); req.AccessKeyID != "" {
		patch["access_key_id"] = req.AccessKeyID
	}
	if req.SecretAccessKey != "" {
		patch["secret_access_key"] = req.SecretAccessKey
	}

	// Save to database
	_, err := h.settingQueries.PatchGlobalSettingIf(c.Context(), "storage", patch, "storage", func(saved map[string]any, hasSecret bool) error {
		_, newSecret := patch["secret_access_key"]
		if hasSecret && !newSecret && !sameStorage(saved, utils.GetStringFromMap(patch, "endpoint", savedAddress(saved)), req.AccessKeyID) {
			return errStorageSecret
		}
		return nil
	})
	if errors.Is(err, errStorageSecret) {
		return errStorageSecret
	}
	if err != nil {
		return queryFailure(c, err, "Settings not found", "Failed to save settings")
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
	Endpoint        string `json:"endpoint,omitempty" validate:"omitempty,http_url"` // empty: AWS
	AccessKeyID     string `json:"access_key_id,omitempty"`
	SecretAccessKey string `json:"secret_access_key,omitempty"` // empty: the saved one, see testStorageConfig
}

// TestStorage tests storage configuration
// @Summary Test storage settings
// @Description Writes, reads and deletes a small file and saves nothing. warning tells why the file could not be deleted. The answer 502 storage_failed has the code of S3
// @Tags settings
// @Accept json
// @Produce json
// @Param body body TestStorageRequest true "Storage settings to test"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 502 {object} map[string]any
// @Router /v1/server/settings/storage/test [post]
func (h *SettingsHandler) TestStorage(c fiber.Ctx) error {
	var req TestStorageRequest
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}

	config := storage.Config{Provider: req.Provider}
	if req.Provider == "s3" {
		if req.Bucket == "" || req.Region == "" {
			return fiber.NewError(fiber.StatusBadRequest, "bucket and region are required for S3")
		}
		var err error
		if config, err = h.testStorageConfig(c.Context(), req); err != nil {
			return queryFailure(c, err, "Settings not found", "Failed to load settings")
		}
		if config.Options["access_key_id"] == "" || config.Options["secret_access_key"] == "" {
			return errStorageSecret
		}
	}

	ctx, cancel := context.WithTimeout(c.Context(), storageCheckTimeout)
	defer cancel()
	warning, err := checkStorage(ctx, config)
	if err != nil {
		log.Warn().Err(err).Str("provider", req.Provider).Msg("The check of the storage failed")
		return c.Status(fiber.StatusBadGateway).JSON(webutil.HTTPResponse{
			Message: "The check of the storage failed",
			Code:    webutil.CodeStorageFailed,
			Data:    map[string]any{"error": err.Error()},
		})
	}
	return webutil.Response(c, fiber.StatusOK, "test_storage", map[string]any{"status": "success", "warning": warning})
}

func checkStorage(ctx context.Context, config storage.Config) (warning string, err error) {
	target, err := storage.NewStorage(ctx, config)
	if err != nil {
		return "", err
	}
	return storage.Check(ctx, target)
}

// testStorageConfig is the config of the form. An empty key means the saved one, as when the
// settings are saved, also for another address. The saved secret belongs to the saved address and
// access key: with others in the form it would be used where nobody has entered it.
func (h *SettingsHandler) testStorageConfig(ctx context.Context, req TestStorageRequest) (storage.Config, error) {
	endpoint, keyID, secret := storageAddress(req.Endpoint), strings.TrimSpace(req.AccessKeyID), req.SecretAccessKey
	if secret == "" || keyID == "" {
		settings, err := h.settingQueries.GetAllGlobalSettings(ctx)
		if err != nil {
			return storage.Config{}, err
		}
		saved := settings["storage"]
		if secret == "" && sameStorage(saved, endpoint, keyID) {
			secret = utils.GetStringFromMap(saved, "secret_access_key", "")
		}
		keyID = cmp.Or(keyID, utils.GetStringFromMap(saved, "access_key_id", ""))
	}
	return storage.Config{
		Provider: req.Provider,
		Bucket:   req.Bucket,
		Region:   req.Region,
		Endpoint: endpoint,
		Options:  map[string]string{"access_key_id": keyID, "secret_access_key": secret},
	}, nil
}

// sameStorage tells whether the saved secret may be used: the address and the access key are the saved
// ones. An empty access key means the saved one.
func sameStorage(saved map[string]any, endpoint, keyID string) bool {
	return endpoint == savedAddress(saved) && (keyID == "" || keyID == utils.GetStringFromMap(saved, "access_key_id", ""))
}

func savedAddress(saved map[string]any) string {
	return storageAddress(utils.GetStringFromMap(saved, "endpoint", ""))
}

// storageAddress makes two spellings of an address equal.
func storageAddress(endpoint string) string {
	return strings.TrimRight(strings.TrimSpace(endpoint), "/")
}
