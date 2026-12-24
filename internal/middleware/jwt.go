package middleware

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

func signingKey() []byte {
	return []byte(config.Data().JWTSecret)
}

// AuthType defines the type of authentication used
type AuthType string

const (
	AuthTypeJWT    AuthType = "jwt"
	AuthTypeAPIKey AuthType = "api_key"
)

// AuthContext contains authentication information
type AuthContext struct {
	Type      AuthType
	UserID    string
	AccountID string
	Email     string
	Name      string
	IssuedAt  time.Time // of the access token, in whole seconds; zero for an API key
}

// MyCustomClaims represents JWT token claims
type MyCustomClaims struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Email          string `json:"email"`
	AccountID      string `json:"account_id,omitempty"`
	OrganizationID string `json:"organization_id,omitempty"`
	jwt.RegisteredClaims
}

// APIKeyValidator defines interface for API key validation
type APIKeyValidator interface {
	ValidateAPIKey(keyHash string) (*models.APIKey, error)
	UpdateLastUsed(keyID string) error
}

var apiKeyValidator APIKeyValidator

// SetAPIKeyValidator sets the validator for API keys
func SetAPIKeyValidator(validator APIKeyValidator) {
	apiKeyValidator = validator
}

// CreateTokenWithOrg generates JWT access token with claims and organization ID (15 minutes)
func CreateTokenWithOrg(user *models.User, organizationID string) (string, error) {
	claims := MyCustomClaims{
		ID:             user.ID,
		Name:           user.Name,
		Email:          user.Email,
		AccountID:      user.AccountID,
		OrganizationID: organizationID,
		RegisteredClaims: jwt.RegisteredClaims{
			// Keep user ID also in standard `jti` so callers/tests using RegisteredClaims.ID work.
			ID:        user.ID,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(signingKey())
}

// RefreshTokenTTL is the lifetime of a refresh token.
const RefreshTokenTTL = 7 * 24 * time.Hour

// CreateRefreshToken generates JWT refresh token
func CreateRefreshToken(userID string) (string, error) {
	// Include a unique ID so tokens differ even if issued within the same second.
	// ValidateRefreshToken reads the exact issue time from it: `iat` has whole seconds only.
	nonce := strconv.FormatInt(time.Now().UnixNano(), 10)
	claims := jwt.RegisteredClaims{
		Subject:   userID,
		ID:        nonce,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(RefreshTokenTTL)),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		NotBefore: jwt.NewNumericDate(time.Now()),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(signingKey())
}

// ValidateRefreshToken validates refresh token and returns user ID and issue time
func ValidateRefreshToken(tokenString string) (string, time.Time, error) {
	token, err := jwt.ParseWithClaims(tokenString, &jwt.RegisteredClaims{}, func(token *jwt.Token) (any, error) {
		return signingKey(), nil
	})
	if err != nil {
		return "", time.Time{}, errors.New("invalid refresh token")
	}

	claims, ok := token.Claims.(*jwt.RegisteredClaims)
	if !ok || !token.Valid {
		return "", time.Time{}, errors.New("invalid refresh token")
	}

	nanos, err := strconv.ParseInt(claims.ID, 10, 64)
	if err != nil {
		return "", time.Time{}, errors.New("invalid refresh token")
	}

	return claims.Subject, time.Unix(0, nanos), nil
}

// ValidateToken parses and validates JWT token
func ValidateToken(tokenString string) (*MyCustomClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &MyCustomClaims{}, func(token *jwt.Token) (any, error) {
		return signingKey(), nil
	})
	if err != nil {
		return nil, errors.New("unauthorized")
	}

	claims, ok := token.Claims.(*MyCustomClaims)
	if !ok || !token.Valid {
		return nil, errors.New("unauthorized")
	}

	return claims, nil
}

// HashAPIKey creates SHA256 hash of API key
func HashAPIKey(key string) string {
	hash := sha256.Sum256([]byte(key))
	return hex.EncodeToString(hash[:])
}

// Protected authenticates requests using JWT or API Key
func Protected() fiber.Handler {
	return func(c fiber.Ctx) error {
		// Try API Key first (X-API-Key header)
		apiKey := c.Get("X-API-Key")
		if apiKey != "" {
			if apiKeyValidator == nil {
				return webutil.Response(c, fiber.StatusUnauthorized, "Unauthorized", nil)
			}

			keyHash := HashAPIKey(apiKey)
			keyModel, err := apiKeyValidator.ValidateAPIKey(keyHash)
			if errors.Is(err, pgx.ErrNoRows) {
				return webutil.Response(c, fiber.StatusUnauthorized, "Unauthorized", nil)
			}
			if err != nil {
				return err
			}

			// Check if key is enabled and not expired
			if !keyModel.Enabled {
				return webutil.Response(c, fiber.StatusForbidden, "API key is disabled", nil)
			}
			if keyModel.ExpiresAt != nil && keyModel.ExpiresAt.Before(time.Now()) {
				return webutil.Response(c, fiber.StatusForbidden, "API key has expired", nil)
			}

			go func(id string) {
				_ = apiKeyValidator.UpdateLastUsed(id)
			}(keyModel.ID)

			c.Locals("auth", &AuthContext{
				Type:      AuthTypeAPIKey,
				UserID:    keyModel.AccountID,
				AccountID: keyModel.AccountID,
			})
			c.Locals("user_id", keyModel.AccountID)
			c.Locals("account_id", keyModel.AccountID)

			return c.Next()
		}

		// Try JWT token (Authorization header)
		accessToken := c.Get("Authorization")
		if accessToken == "" {
			return webutil.Response(c, fiber.StatusUnauthorized, "Unauthorized", nil)
		}

		accessToken = strings.TrimPrefix(accessToken, "Bearer ")
		claims, err := ValidateToken(accessToken)
		if err != nil {
			return webutil.Response(c, fiber.StatusUnauthorized, "Unauthorized", nil)
		}

		// Store auth context
		c.Locals("auth", &AuthContext{
			Type:      AuthTypeJWT,
			UserID:    claims.ID,
			AccountID: claims.AccountID,
			Email:     claims.Email,
			Name:      claims.Name,
			IssuedAt:  claims.IssuedAt.Time,
		})

		// Also store user_id, account_id and organization_id for easier access
		c.Locals("user_id", claims.ID)
		if claims.AccountID != "" {
			c.Locals("account_id", claims.AccountID)
		}
		if claims.OrganizationID != "" {
			c.Locals("organization_id", claims.OrganizationID)
		}

		return c.Next()
	}
}

// GetAuthContext retrieves authentication context from fiber locals
func GetAuthContext(c fiber.Ctx) *AuthContext {
	auth, ok := c.Locals("auth").(*AuthContext)
	if !ok {
		return nil
	}
	return auth
}
