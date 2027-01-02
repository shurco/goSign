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

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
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

// RefreshTokenTTL is the lifetime of a refresh token: a session that is not renewed for so long ends.
const RefreshTokenTTL = 7 * 24 * time.Hour

// RefreshCookie is the cookie that keeps the refresh token in the browser, see internal/session.
const RefreshCookie = "firmisto_refresh"

// Claims are the claims of an access or a refresh token: the subject is the user.
type Claims struct {
	Type      string `json:"typ"`
	OrgID     string `json:"org,omitempty"` // of an access token
	SessionID string `json:"sid"`           // the token works while the session does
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
func NewToken(typ, userID, orgID, sessionID string) (raw, id string, err error) {
	ttl := accessTokenTTL
	if typ == TokenRefresh {
		ttl = RefreshTokenTTL
	}

	now := time.Now()
	claims := Claims{
		Type:      typ,
		OrgID:     orgID,
		SessionID: sessionID,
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
		_ = validator.UpdateLastUsed(context.WithoutCancel(ctx), key.OrganizationID, key.ID) // the request may end first
	}()

	return authz.Principal{OrgID: key.OrganizationID, Role: key.Role, Kind: authz.KindAPIKey, KeyID: key.ID}, nil
}

// ErrSessionEnded means that the session of the token has ended, maybe while the request was running.
var ErrSessionEnded = webutil.NewError(fiber.StatusUnauthorized, webutil.CodeSessionRevoked, "Your session has ended. Please sign in again.")

// tokenPrincipal returns the principal of an access token. The rights come from the database
// on every request, so a removed member loses them while the token is still valid. The same query
// looks at the session, so a closed session stops at once.
func tokenPrincipal(c fiber.Ctx) (authz.Principal, error) {
	claims, err := ParseToken(strings.TrimPrefix(c.Get("Authorization"), "Bearer "), TokenAccess)
	if err != nil || claims.Subject == "" || claims.OrgID == "" || claims.SessionID == "" {
		return authz.Principal{}, fiber.ErrUnauthorized
	}

	membership, err := queries.DB.MembershipQueries.ResolveRequest(c.Context(), claims.OrgID, claims.Subject, claims.SessionID)
	if errors.Is(err, pgx.ErrNoRows) { // the session has ended, or the person has left the organization
		return authz.Principal{}, ErrSessionEnded
	}
	if err != nil {
		return authz.Principal{}, err
	}

	return authz.Principal{
		UserID:      claims.Subject,
		OrgID:       claims.OrgID,
		Role:        membership.Role,
		ServerAdmin: membership.ServerAdmin,
		Kind:        authz.KindUser,
		SessionID:   claims.SessionID,
	}, nil
}
