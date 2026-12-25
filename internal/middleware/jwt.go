package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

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

// Values of Claims.Type.
const (
	TokenAccess  = "access"
	TokenRefresh = "refresh"
)

const accessTokenTTL = 15 * time.Minute

// RefreshTokenTTL is the lifetime of a refresh token.
const RefreshTokenTTL = 7 * 24 * time.Hour

// Claims are the claims of an access or a refresh token: the subject is the user.
type Claims struct {
	Type           string `json:"typ"`
	OrgID          string `json:"org"`
	SessionVersion int    `json:"sv"` // the token works while the user has the same one
	jwt.RegisteredClaims
}

// APIKeyValidator defines interface for API key validation
type APIKeyValidator interface {
	ValidateAPIKey(ctx context.Context, keyHash string) (*models.APIKey, error)
	UpdateLastUsed(ctx context.Context, orgID, keyID string) error
}

var apiKeyValidator APIKeyValidator

// SetAPIKeyValidator sets the validator for API keys
func SetAPIKeyValidator(validator APIKeyValidator) {
	apiKeyValidator = validator
}

// NewToken returns a signed token of the given type and its id.
func NewToken(typ, userID, orgID string, sessionVersion int) (raw, id string, err error) {
	ttl := accessTokenTTL
	if typ == TokenRefresh {
		ttl = RefreshTokenTTL
	}

	now := time.Now()
	claims := Claims{
		Type:           typ,
		OrgID:          orgID,
		SessionVersion: sessionVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			ID:        uuid.NewV4().String(),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
		},
	}

	raw, err = jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(signingKey())
	return raw, claims.ID, err
}

// ParseToken checks a token of the given type and returns its claims. It does not know if
// the session has ended.
func ParseToken(raw, typ string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) {
		return signingKey(), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	if claims.Type != typ {
		return nil, fmt.Errorf("token type is %q, want %q", claims.Type, typ)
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
			principal, err = keyPrincipal(c.Context(), apiKey)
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
func keyPrincipal(ctx context.Context, apiKey string) (authz.Principal, error) {
	validator := apiKeyValidator
	if validator == nil {
		return authz.Principal{}, fiber.ErrUnauthorized
	}

	key, err := validator.ValidateAPIKey(ctx, HashAPIKey(apiKey))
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
		_ = validator.UpdateLastUsed(context.WithoutCancel(ctx), key.AccountID, key.ID) // the request may end first
	}()

	return authz.Principal{OrgID: key.AccountID, Kind: authz.KindAPIKey}, nil
}

// ErrSessionEnded means that the session of the token has ended, maybe while the request was running.
var ErrSessionEnded = webutil.NewError(fiber.StatusUnauthorized, webutil.CodeSessionRevoked, "Your session has ended. Please sign in again.")

type sessionVersionKey struct{}

// SessionVersion is the session version in the access token of the request; zero for an API key.
func SessionVersion(c fiber.Ctx) int {
	return fiber.Locals[int](c, sessionVersionKey{})
}

// tokenPrincipal returns the principal of an access token. The rights come from the database
// on every request, so a removed member loses them while the token is still valid. The session
// version comes with them, so a password change ends the old tokens at once.
func tokenPrincipal(c fiber.Ctx) (authz.Principal, error) {
	claims, err := ParseToken(strings.TrimPrefix(c.Get("Authorization"), "Bearer "), TokenAccess)
	if err != nil || claims.Subject == "" || claims.OrgID == "" {
		return authz.Principal{}, fiber.ErrUnauthorized
	}

	principal, sessionVersion, err := memberPrincipal(c, claims.OrgID, claims.Subject)
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.Principal{}, webutil.NewError(fiber.StatusUnauthorized, webutil.CodeSessionRevoked, "You no longer have access to this organization")
	}
	if err != nil {
		return authz.Principal{}, err
	}
	if claims.SessionVersion != sessionVersion {
		return authz.Principal{}, ErrSessionEnded
	}

	c.Locals(sessionVersionKey{}, sessionVersion)
	return principal, nil
}

// memberPrincipal returns the user as a member of the organization, and the session version
// of the user. The error wraps pgx.ErrNoRows if the user is not in it.
func memberPrincipal(c fiber.Ctx, orgID, userID string) (authz.Principal, int, error) {
	membership, err := queries.DB.MembershipQueries.Resolve(c.Context(), orgID, userID)
	if err != nil {
		return authz.Principal{}, 0, err
	}
	return authz.Principal{
		UserID:      userID,
		OrgID:       orgID,
		Role:        membership.Role,
		ServerAdmin: membership.ServerAdmin,
		Kind:        authz.KindUser,
	}, membership.SessionVersion, nil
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

	principal, _, err := memberPrincipal(c, orgID, current.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.ErrNotFound
	}
	if err != nil {
		return err
	}
	authz.Set(c, principal)
	return c.Next()
}
