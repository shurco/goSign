package middleware

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

func signingKey() []byte {
	return []byte(config.Data().JWTSecret)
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

// Protected authenticates requests using JWT or API Key and stores who sends them for authz.
func Protected() fiber.Handler {
	return func(c fiber.Ctx) error {
		var (
			principal authz.Principal
			err       error
		)
		if apiKey := c.Get("X-API-Key"); apiKey != "" {
			principal, err = keyPrincipal(apiKey)
		} else {
			principal, err = tokenPrincipal(c)
		}
		if err != nil {
			return err
		}

		authz.Set(c, principal)
		return c.Next()
	}
}

// keyPrincipal returns the principal of an API key: an organization without a user.
func keyPrincipal(apiKey string) (authz.Principal, error) {
	validator := apiKeyValidator
	if validator == nil {
		return authz.Principal{}, fiber.ErrUnauthorized
	}

	key, err := validator.ValidateAPIKey(HashAPIKey(apiKey))
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.Principal{}, fiber.ErrUnauthorized
	}
	if err != nil {
		return authz.Principal{}, err
	}

	// Check if key is enabled and not expired
	if !key.Enabled {
		return authz.Principal{}, fiber.NewError(fiber.StatusForbidden, "API key is disabled")
	}
	if key.ExpiresAt != nil && key.ExpiresAt.Before(time.Now()) {
		return authz.Principal{}, fiber.NewError(fiber.StatusForbidden, "API key has expired")
	}

	go func() {
		_ = validator.UpdateLastUsed(key.ID)
	}()

	return authz.Principal{OrgID: key.AccountID, Kind: authz.KindAPIKey}, nil
}

type issuedAtKey struct{}

// TokenIssuedAt is when the access token of the request was issued, in whole seconds;
// zero for an API key.
func TokenIssuedAt(c fiber.Ctx) time.Time {
	return fiber.Locals[time.Time](c, issuedAtKey{})
}

// tokenPrincipal returns the principal of an access token. The rights come from the database
// on every request, so a removed member loses them while the token is still valid.
func tokenPrincipal(c fiber.Ctx) (authz.Principal, error) {
	claims, err := ValidateToken(strings.TrimPrefix(c.Get("Authorization"), "Bearer "))
	if err != nil {
		return authz.Principal{}, fiber.ErrUnauthorized
	}

	// The organization the user has switched to, else the one they open after signing in.
	orgID := cmp.Or(claims.OrganizationID, claims.AccountID)
	if claims.ID == "" || orgID == "" {
		return authz.Principal{}, fiber.ErrUnauthorized
	}

	principal, err := memberPrincipal(c, orgID, claims.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.Principal{}, webutil.NewError(fiber.StatusUnauthorized, webutil.CodeSessionRevoked, "You no longer have access to this organization")
	}
	if err != nil {
		return authz.Principal{}, err
	}

	c.Locals(issuedAtKey{}, claims.IssuedAt.Time)
	return principal, nil
}

// memberPrincipal returns the user as a member of the organization. The error wraps
// pgx.ErrNoRows if the user is not in it.
func memberPrincipal(c fiber.Ctx, orgID, userID string) (authz.Principal, error) {
	membership, err := queries.DB.MembershipQueries.Resolve(c.Context(), orgID, userID)
	if err != nil {
		return authz.Principal{}, err
	}
	return authz.Principal{
		UserID:      userID,
		OrgID:       orgID,
		Role:        membership.Role,
		ServerAdmin: membership.ServerAdmin,
		Kind:        authz.KindUser,
	}, nil
}

// PathOrganization makes the organization from the path the one of the request, with the role
// the user has in it, so that the checks after it are about that organization.
// One the user is not in answers 404. An API key stays in its own organization.
func PathOrganization(c fiber.Ctx) error {
	orgID, err := webutil.UUIDParam(c, "organization_id")
	if err != nil {
		return err
	}

	current := authz.From(c)
	if orgID == current.OrgID {
		return c.Next()
	}
	if current.Kind != authz.KindUser {
		return fiber.ErrNotFound
	}

	principal, err := memberPrincipal(c, orgID, current.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.ErrNotFound
	}
	if err != nil {
		return err
	}
	authz.Set(c, principal)
	return c.Next()
}
