// Package session keeps who is signed in. A session is one sign-in: the access token names it and
// lives 15 minutes, the refresh token is in a cookie that scripts cannot read, changes with every
// renewal and keeps the session alive.
package session

import (
	"context"
	"errors"
	"strings"
	"time"
	"uuid"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// Method is how the person has proved who they are.
type Method string

const (
	Password Method = "password"
	OIDC     Method = "oidc"
)

const (
	// A session ends after idle without a renewal, and after longest however often it is renewed.
	idle    = middleware.RefreshTokenTTL
	longest = 30 * 24 * time.Hour
	// reuseGrace is how long the refresh token before the current one is still good. Two tabs of a
	// browser have one cookie and may renew at the same moment. Later it means that somebody else has
	// a copy of the token, and the session ends.
	reuseGrace = 30 * time.Second
)

// errRefreshRefused answers a refresh token that does not renew a session.
var errRefreshRefused = webutil.NewError(fiber.StatusUnauthorized, webutil.CodeTokenInvalid, "Refresh token not found or revoked")

// Create signs the browser of the request in: it stores a session, sets the cookie with its refresh
// token and returns the access token. The session opens the last organization of the user.
//
// The session whose cookie this one replaces is closed: the browser has no way to it any more.
//
// user is the row as it was read when the person proved who they are. If the password or 2FA has
// changed since, or the user is archived, there is no session and the error is middleware.ErrSessionEnded.
// The route must refuse other sites, see middleware.SameOrigin.
func Create(c fiber.Ctx, user *queries.UserRecord, method Method) (access string, err error) {
	id := uuid.NewV4().String()
	refresh, _, err := middleware.NewToken(middleware.TokenRefresh, user.ID, "", id)
	if err != nil {
		return "", err
	}
	orgID, err := queries.DB.CreateSession(c.Context(), queries.NewSession{
		ID: id, User: user, Method: string(method), RefreshToken: refresh,
		UserAgent: userAgent(c), IP: c.IP(), TTL: idle,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", middleware.ErrSessionEnded
	}
	if err != nil {
		return "", err
	}
	if err := closeSessionOf(c.Context(), c.Cookies(middleware.RefreshCookie)); err != nil {
		log.Warn().Err(err).Str("user_id", user.ID).Msg("The session before the sign-in is still open")
	}
	setCookie(c, refresh, time.Now().Add(idle))
	return accessToken(user.ID, orgID, id)
}

// Rotate renews the session of the cookie: it returns a new access token and puts a new refresh token
// in the cookie. Who sends the token before the current one within reuseGrace gets an access token
// only: the other tab has the cookie already. Any other old token ends the session.
func Rotate(c fiber.Ctx) (access string, err error) {
	ctx := c.Context()
	raw := c.Cookies(middleware.RefreshCookie)
	claims, err := middleware.ParseToken(raw, middleware.TokenRefresh)
	if err != nil {
		return "", errRefreshRefused
	}
	next, _, err := middleware.NewToken(middleware.TokenRefresh, claims.Subject, "", claims.SessionID)
	if err != nil {
		return "", err
	}

	renewed, err := queries.DB.RotateSession(ctx, queries.Renewal{
		SessionID: claims.SessionID, Old: raw, New: next,
		UserAgent: userAgent(c), IP: c.IP(), Idle: idle, Longest: longest,
	})
	if err == nil {
		setCookie(c, next, renewed.ExpiresAt)
		return accessToken(renewed.UserID, renewed.OrganizationID, claims.SessionID)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}

	used, err := queries.DB.SessionOfUsedToken(ctx, claims.SessionID, raw, reuseGrace)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errRefreshRefused
	}
	if err != nil {
		return "", err
	}
	if !used.JustReplaced {
		if err := Revoke(ctx, used.UserID, claims.SessionID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		log.Warn().Str("user_id", used.UserID).Str("session_id", claims.SessionID).Str("ip", c.IP()).
			Msg("A used refresh token was sent again: the session is closed")
		return "", errRefreshRefused
	}
	return accessToken(used.UserID, used.OrganizationID, claims.SessionID)
}

// Switch moves the session of the request to another organization and returns an access token for
// it. The refresh token stays as it is. The error is middleware.ErrSessionEnded if the session has
// ended while the request was running.
func Switch(c fiber.Ctx, orgID string) (access string, err error) {
	p := authz.From(c)
	opened, err := queries.DB.SwitchSession(c.Context(), orgID, p.UserID, p.SessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", middleware.ErrSessionEnded
	}
	if err != nil {
		return "", err
	}
	return accessToken(p.UserID, opened, p.SessionID)
}

// End closes the session of the cookie and takes the cookie away. A cookie that is expired or not
// ours has no session to close.
func End(c fiber.Ctx) error {
	// The cookie goes only once the session is closed: after a failure the person can try again.
	if err := closeSessionOf(c.Context(), c.Cookies(middleware.RefreshCookie)); err != nil {
		return err
	}
	setCookie(c, "", time.Unix(0, 0))
	return nil
}

// closeSessionOf closes the session of a refresh token. Any other text names none.
func closeSessionOf(ctx context.Context, token string) error {
	claims, err := middleware.ParseToken(token, middleware.TokenRefresh)
	if err == nil {
		err = Revoke(ctx, claims.Subject, claims.SessionID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	return nil // nothing to close
}

// Revoke closes one session of the user. The error wraps pgx.ErrNoRows if the user has no such session.
func Revoke(ctx context.Context, userID, sessionID string) error {
	return queries.DB.RevokeSession(ctx, userID, sessionID)
}

// RevokeOthers closes all sessions of the user but keep; an empty keep closes all of them. A change
// of the credentials does it in its own transaction, see queries.UserQueries.
func RevokeOthers(ctx context.Context, userID, keep string) error {
	return queries.RevokeSessions(ctx, queries.DB.Pool, userID, keep)
}

// List returns the sessions of the user that work.
func List(ctx context.Context, userID string) ([]models.Session, error) {
	return queries.DB.ListSessions(ctx, userID)
}

func accessToken(userID, orgID, sessionID string) (string, error) {
	raw, _, err := middleware.NewToken(middleware.TokenAccess, userID, orgID, sessionID)
	return raw, err
}

// userAgent is the name of the browser as the database can store it.
func userAgent(c fiber.Ctx) string {
	const limit = 512
	agent := c.Get(fiber.HeaderUserAgent)
	agent = agent[:min(len(agent), limit)]
	return strings.ToValidUTF8(strings.ReplaceAll(agent, "\x00", ""), "")
}
