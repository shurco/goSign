package services

import (
	"errors"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/storage/redis"
)

// ErrSessionEnded means that a password reset has ended the session the new tokens were asked for.
var ErrSessionEnded = errors.New("session ended by a password reset")

func sessionCutoffKey(userID string) string {
	return "session_cutoff:" + userID
}

// EndUserSessions keeps every session the user has now from getting new tokens.
// Access tokens that are already issued stay valid until they expire.
func EndUserSessions(userID string) error {
	return redis.Conn.Set(sessionCutoffKey(userID), time.Now().UnixNano(), middleware.RefreshTokenTTL)
}

func checkSessionAlive(userID string, provenAt time.Time) error {
	cutoff, err := redis.Conn.Get(sessionCutoffKey(userID)).Int64()
	if errors.Is(err, goredis.Nil) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to read session cutoff: %w", err)
	}
	if !provenAt.After(time.Unix(0, cutoff)) {
		return ErrSessionEnded
	}
	return nil
}

// IssueAuthTokens creates an access/refresh token pair for the user and stores
// the refresh token in Redis. organizationID is embedded into the access token
// claims when non-empty.
//
// provenAt is when the user proved who they are: the issue time of the token that is
// exchanged, or the start of the sign-in. It returns ErrSessionEnded if EndUserSessions
// was called since then.
func IssueAuthTokens(user *queries.UserRecord, organizationID string, provenAt time.Time) (access, refresh string, err error) {
	if err := checkSessionAlive(user.ID, provenAt); err != nil {
		return "", "", err
	}

	modelUser := &models.User{
		ID:        user.ID,
		AccountID: user.AccountID,
		Name:      fmt.Sprintf("%s %s", user.FirstName, user.LastName),
		Email:     user.Email,
	}

	access, err = middleware.CreateTokenWithOrg(modelUser, organizationID)
	if err != nil {
		return "", "", fmt.Errorf("failed to create access token: %w", err)
	}

	refresh, err = middleware.CreateRefreshToken(user.ID)
	if err != nil {
		return "", "", fmt.Errorf("failed to create refresh token: %w", err)
	}

	// The refresh flow requires this key in Redis; treat store failure as fatal.
	if err := redis.Conn.Set(fmt.Sprintf("refresh_token:%s", refresh), user.ID, middleware.RefreshTokenTTL); err != nil {
		return "", "", fmt.Errorf("failed to store refresh token: %w", err)
	}

	return access, refresh, nil
}
