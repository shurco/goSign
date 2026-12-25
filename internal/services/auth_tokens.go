package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/storage/redis"
)

// RefreshTokenKey is the Redis key that keeps a refresh token usable. It has the id of the
// token, so Redis never holds the token itself.
func RefreshTokenKey(id string) string {
	return "refresh:" + id
}

// IssueAuthTokens creates an access and a refresh token for the user in the organization and
// makes the refresh token usable. An empty orgID means the last organization of the user. If
// the user is not in the organization, the tokens are for the personal one.
//
// sessionVersion is the version the user had when they proved who they are: it comes from the
// token of the request, or was read together with the password. If it is not the current one,
// or the user is archived, the error is middleware.ErrSessionEnded.
func IssueAuthTokens(ctx context.Context, userID, orgID string, sessionVersion int) (access, refresh string, err error) {
	organizationID, current, err := queries.DB.ResolveSession(ctx, userID, orgID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && current != sessionVersion) {
		return "", "", middleware.ErrSessionEnded
	}
	if err != nil {
		return "", "", err
	}

	access, _, err = middleware.NewToken(middleware.TokenAccess, userID, organizationID, sessionVersion)
	if err != nil {
		return "", "", fmt.Errorf("failed to create access token: %w", err)
	}

	refresh, id, err := middleware.NewToken(middleware.TokenRefresh, userID, organizationID, sessionVersion)
	if err != nil {
		return "", "", fmt.Errorf("failed to create refresh token: %w", err)
	}

	// The refresh flow requires this key in Redis; treat store failure as fatal.
	if err := redis.Conn.Set(RefreshTokenKey(id), userID, middleware.RefreshTokenTTL); err != nil {
		return "", "", fmt.Errorf("failed to store refresh token: %w", err)
	}

	return access, refresh, nil
}

// RevokeRefreshToken makes the refresh token unusable. One that is expired or not ours is so already.
func RevokeRefreshToken(raw string) {
	claims, err := middleware.ParseToken(raw, middleware.TokenRefresh)
	if err != nil {
		return
	}
	if _, err := redis.Conn.Delete(context.Background(), RefreshTokenKey(claims.ID)); err != nil {
		log.Error().Err(err).Msg("Failed to delete refresh token")
	}
}
