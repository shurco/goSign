package api

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/oidc"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/geolocation"
	"github.com/shurco/firmisto/pkg/security/password"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// GeoLocator tells where an address is; nil while that is not known, see workerclient.GeoLocator.
type GeoLocator interface {
	GetLocation(ip string) *geolocation.Location
}

// UserHandler handles user-related API requests
type UserHandler struct {
	userQueries *queries.UserQueries
	geo         GeoLocator
}

// NewUserHandler creates a new user handler
func NewUserHandler(userQueries *queries.UserQueries, geo GeoLocator) *UserHandler {
	return &UserHandler{
		userQueries: userQueries,
		geo:         geo,
	}
}

// GetCurrentUser returns current authenticated user's information
// @Summary Get current user
// @Description Get the own profile, the current organization with the role in it, what the user may do there (permissions), and whether the user is an administrator of the server
// @Tags users
// @Produce json
// @Success 200 {object} models.Profile
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/users/me [get]
func (h *UserHandler) GetCurrentUser(c fiber.Ctx) error {
	return h.respondWithProfile(c, "User retrieved successfully")
}

// UpdateCurrentUser changes the name and the language of the user.
// @Summary Update current user
// @Description Change the first name, last name and language. A missing field stays as it is
// @Tags users
// @Accept json
// @Produce json
// @Param request body models.UpdateProfile true "Update data"
// @Success 200 {object} models.Profile
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/users/me [patch]
func (h *UserHandler) UpdateCurrentUser(c fiber.Ctx) error {
	var req models.UpdateProfile
	if err := webutil.BindJSON(c, &req, func() {
		trimSpace(req.FirstName)
		trimSpace(req.LastName)
	}); err != nil {
		return err
	}
	if req == (models.UpdateProfile{}) {
		return fiber.NewError(fiber.StatusBadRequest, "At least one field must be provided")
	}

	if err := h.userQueries.UpdateProfile(c.Context(), authz.From(c).UserID, req); err != nil {
		return queryFailure(c, err, "User not found", "Failed to update user")
	}
	return h.respondWithProfile(c, "User updated successfully")
}

func (h *UserHandler) respondWithProfile(c fiber.Ctx, message string) error {
	principal := authz.From(c)
	profile, err := h.userQueries.GetProfile(c.Context(), principal.OrgID, principal.UserID)
	if err != nil {
		return queryFailure(c, err, "User not found", "Failed to get user")
	}
	profile.Permissions = principal.Permissions()
	if profile.User.OIDC, err = h.linkedSignIn(c.Context(), principal.UserID); err != nil {
		return err
	}
	// If nobody knows, the send page tries, and the refusal says the rest.
	ready, err := mail.Ready(c.Context())
	profile.MailReady = ready || (err != nil && !errors.Is(err, queries.ErrSecretUnreadable))
	return webutil.Response(c, fiber.StatusOK, message, profile)
}

// linkedSignIn is the link of the user to the sign-in provider of the server, nil without one.
func (h *UserHandler) linkedSignIn(ctx context.Context, userID string) (*models.ProfileOIDC, error) {
	settings, err := oidc.Load(ctx)
	if err != nil || !settings.Enabled() {
		return nil, err
	}
	email, err := h.userQueries.IdentityEmail(ctx, userID, settings.Issuer)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &models.ProfileOIDC{Label: settings.ButtonLabel, Email: email}, nil
}

// ChangePassword sets a new password. It ends the other sessions of the user.
// @Summary Change the own password
// @Description Set a new password and end all other sessions. The current one stays
// @Tags users
// @Accept json
// @Produce json
// @Param request body models.ChangePassword true "Current and new password"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/users/me/password [post]
func (h *UserHandler) ChangePassword(c fiber.Ctx) error {
	var req models.ChangePassword
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}
	if err := webutil.CheckNewPassword(req.NewPassword); err != nil {
		return err
	}

	principal := authz.From(c)
	user, err := h.userWithPassword(c, req.CurrentPassword)
	if err != nil {
		return err
	}

	hashedPassword, err := password.GeneratePassword(req.NewPassword)
	if err != nil {
		return err
	}
	err = h.userQueries.UpdatePassword(c.Context(), user.ID, principal.SessionID, hashedPassword)
	if errors.Is(err, pgx.ErrNoRows) {
		return middleware.ErrSessionEnded
	}
	if err != nil {
		return err
	}

	log.Info().Str("user_id", user.ID).Msg("Password changed")

	return webutil.Response(c, fiber.StatusOK, "Password changed", nil)
}

// userWithPassword returns the user of the request if the password is theirs. An account that the
// sign-in provider has made has none and sets the first one with the link for a forgotten password.
func (h *UserHandler) userWithPassword(c fiber.Ctx, given string) (*queries.UserRecord, error) {
	user, err := h.userQueries.GetUserByID(c.Context(), authz.From(c).UserID)
	if err != nil {
		return nil, err
	}
	if user.Password == "" {
		return nil, webutil.NewError(fiber.StatusBadRequest, webutil.CodePasswordNotSet, "The account has no password yet. Set one with the link for a forgotten password")
	}
	if !password.ComparePasswords(user.Password, given) {
		return nil, webutil.NewError(fiber.StatusBadRequest, webutil.CodeCurrentPasswordInvalid, "The current password is wrong")
	}
	return user, nil
}

// Who knows one password must not use the server to write to strangers.
var (
	emailChangesPerUser    = middleware.Limit{Name: "change_email_user", Max: 5, Window: time.Hour}
	emailChangesPerAddress = middleware.Limit{Name: "change_email_address", Max: 5, Window: time.Hour}
)

// RequestEmailChange sends a link to the new address. Nothing changes until it is opened, see
// ChangeEmail in the public handlers.
// @Summary Ask for another email address
// @Description Send a link to the new address. The address changes when the link is confirmed: POST /v1/auth/change-email. The answer is the same if another user has the address, but then no email goes out. Errors: 400 current_password_invalid, 400 password_not_set, 429 rate_limited after 5 links in an hour, 503 email_not_configured
// @Tags users
// @Accept json
// @Produce json
// @Param request body models.ChangeEmail true "Password and new address"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Failure 503 {object} map[string]any
// @Router /v1/users/me/email [post]
func (h *UserHandler) RequestEmailChange(c fiber.Ctx) error {
	var req models.ChangeEmail
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}
	ctx := c.Context()
	if err := mail.Require(ctx); err != nil {
		return err
	}

	user, err := h.userWithPassword(c, req.Password)
	if err != nil {
		return err
	}
	if strings.EqualFold(req.NewEmail, user.Email) {
		return fiber.NewError(fiber.StatusBadRequest, "This is your email already")
	}

	if err := emailChangesPerUser.Take(c, user.ID); err != nil {
		return err
	}
	if err := emailChangesPerAddress.Take(c, middleware.EmailKey(req.NewEmail)); err != nil {
		return err
	}

	// The job looks whether the address is free, so that neither the answer nor its time tells it.
	err = h.userQueries.RequestEmailChange(ctx, user.ID, authz.From(c).SessionID, req.NewEmail, func(tx queries.Querier, requestID string) error {
		return jobs.Enqueue(ctx, tx, jobs.KindChangeEmail, jobs.ChangeEmail{RequestID: requestID}, time.Time{})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return middleware.ErrSessionEnded
	}
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "If nobody uses this address, a link has been sent to it", nil)
}

// RegisterRoutes registers user routes
func (h *UserHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/me", authz.Require(authz.ProfileManage), h.GetCurrentUser)
	router.Patch("/me", authz.Require(authz.ProfileManage), h.UpdateCurrentUser)
	router.Post("/me/email", authz.Require(authz.ProfileManage), h.RequestEmailChange)
	router.Post("/me/password", authz.Require(authz.ProfileManage), h.ChangePassword)
	router.Get("/me/sessions", authz.Require(authz.ProfileManage), h.ListSessions)
	router.Delete("/me/sessions", authz.Require(authz.ProfileManage), h.RevokeOtherSessions)
	router.Delete("/me/sessions/:session_id", authz.Require(authz.ProfileManage), h.RevokeSession)
}
