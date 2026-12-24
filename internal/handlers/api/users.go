package api

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/pkg/security/password"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// UserHandler handles user-related API requests
type UserHandler struct {
	userQueries *queries.UserQueries
}

// NewUserHandler creates a new user handler
func NewUserHandler(userQueries *queries.UserQueries) *UserHandler {
	return &UserHandler{
		userQueries: userQueries,
	}
}

// GetCurrentUser returns current authenticated user's information
// @Summary Get current user
// @Description Get current authenticated user's profile information
// @Tags users
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/users/me [get]
func (h *UserHandler) GetCurrentUser(c fiber.Ctx) error {
	userID := authz.From(c).UserID

	// Get user from database
	user, err := h.userQueries.GetUserByID(c.Context(), userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return webutil.Response(c, fiber.StatusNotFound, "User not found", nil)
		}
		log.Error().Err(err).Str("user_id", userID).Msg("Failed to get user")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to get user", nil)
	}
	if user == nil {
		return webutil.Response(c, fiber.StatusNotFound, "User not found", nil)
	}

	// Return user data (without sensitive information like password)
	return webutil.Response(c, fiber.StatusOK, "User retrieved successfully", map[string]any{
		"id":         user.ID,
		"account_id": user.AccountID,
		"first_name": user.FirstName,
		"last_name":  user.LastName,
		"email":      user.Email,
		"role":       user.Role,
	})
}

// ChangePassword sets a new password. It ends all sessions of the user; the caller goes on
// with the returned token pair, in the same organization.
// @Summary Change the own password
// @Description Set a new password, end all sessions and get new tokens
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
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	if err := webutil.ValidateStruct(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	principal := authz.From(c)
	user, err := h.userQueries.GetUserByID(c.Context(), principal.UserID)
	if err != nil {
		return err
	}
	if !password.ComparePasswords(user.Password, req.CurrentPassword) {
		return webutil.NewError(fiber.StatusBadRequest, webutil.CodeCurrentPasswordInvalid, "The current password is wrong")
	}

	hashedPassword, err := password.GeneratePassword(req.NewPassword)
	if err != nil {
		return err
	}
	sessionVersion, err := h.userQueries.UpdatePassword(c.Context(), user.ID, hashedPassword, user.SessionVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return middleware.ErrSessionEnded
	}
	if err != nil {
		return err
	}

	accessToken, refreshToken, err := services.IssueAuthTokens(c.Context(), user.ID, principal.OrgID, sessionVersion)
	if err != nil {
		return err
	}

	log.Info().Str("user_id", user.ID).Msg("Password changed")

	return webutil.Response(c, fiber.StatusOK, "Password changed", map[string]string{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"token_type":    "Bearer",
	})
}

// RegisterRoutes registers user routes
func (h *UserHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/me", authz.Require(authz.ProfileManage), h.GetCurrentUser)
	router.Post("/me/password", authz.Require(authz.ProfileManage), h.ChangePassword)
}
