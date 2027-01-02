package services

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"time"

	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/models"
)

// APIKeyRepository defines interface for API key storage operations
type APIKeyRepository interface {
	GetByKeyHash(ctx context.Context, keyHash string) (*models.APIKey, error)
	UpdateLastUsed(ctx context.Context, orgID, keyID string, lastUsed time.Time) error
	Create(ctx context.Context, orgID string, apiKey *models.APIKey) error
	SetEnabled(ctx context.Context, orgID, keyID string, enabled bool) error
	Delete(ctx context.Context, orgID, keyID string) error
	List(ctx context.Context, orgID string) ([]*models.APIKey, error)
}

// APIKeyService handles API key operations
type APIKeyService struct {
	repo APIKeyRepository
}

// NewAPIKeyService creates new API key service
func NewAPIKeyService(repo APIKeyRepository) *APIKeyService {
	return &APIKeyService{repo: repo}
}

// ValidateAPIKey validates API key and returns key model; returns pgx.ErrNoRows if no key matches
func (s *APIKeyService) ValidateAPIKey(ctx context.Context, keyHash string) (*models.APIKey, error) {
	return s.repo.GetByKeyHash(ctx, keyHash)
}

// UpdateLastUsed updates last used timestamp for API key
func (s *APIKeyService) UpdateLastUsed(ctx context.Context, orgID, keyID string) error {
	return s.repo.UpdateLastUsed(ctx, orgID, keyID, time.Now())
}

// keyPrefix tells an API key of Firmisto from other secrets, also for a scanner of leaked secrets.
const keyPrefix = "fm_live_"

// GenerateAPIKey generates new random API key: the prefix and 32 bytes in 43 characters of base64
func GenerateAPIKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return keyPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

// CreateAPIKey creates new API key of the organization
func (s *APIKeyService) CreateAPIKey(ctx context.Context, orgID, name string, role models.OrganizationRole, expiresAt *time.Time) (string, *models.APIKey, error) {
	// Generate random key
	key, err := GenerateAPIKey()
	if err != nil {
		return "", nil, err
	}

	// Hash the key for storage
	keyHash := middleware.HashAPIKey(key)

	apiKey := &models.APIKey{
		Name:      name,
		Role:      role,
		Hint:      key[len(key)-4:],
		KeyHash:   keyHash,
		Enabled:   true,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := s.repo.Create(ctx, orgID, apiKey); err != nil {
		return "", nil, err
	}

	// Return plain key only once (won't be retrievable later)
	return key, apiKey, nil
}

// SetEnabled enables or disables an API key of the organization
func (s *APIKeyService) SetEnabled(ctx context.Context, orgID, keyID string, enabled bool) error {
	return s.repo.SetEnabled(ctx, orgID, keyID, enabled)
}

// DeleteKey deletes an API key of the organization
func (s *APIKeyService) DeleteKey(ctx context.Context, orgID, keyID string) error {
	return s.repo.Delete(ctx, orgID, keyID)
}

// ListKeys lists all API keys of the organization
func (s *APIKeyService) ListKeys(ctx context.Context, orgID string) ([]*models.APIKey, error) {
	return s.repo.List(ctx, orgID)
}
