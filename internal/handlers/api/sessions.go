package api

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/session"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// The sessions are the sign-ins of the person: API keys are not sessions and are not among them.

// ListSessions shows where the account is signed in, the last used first.
// @Summary List sessions
// @Description The sessions of the own account; current marks the one of the request. Takes limit and cursor
// @Tags users
// @Produce json
// @Success 200 {object} object{items=[]models.Session,next_cursor=string}
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/users/me/sessions [get]
func (h *UserHandler) ListSessions(c fiber.Ctx) error {
	principal := authz.From(c)
	sessions, err := session.List(c.Context(), principal.UserID)
	if err != nil {
		return err
	}
	for i := range sessions {
		sessions[i].Current = sessions[i].ID == principal.SessionID
	}
	page, err := pageOf(c, sessions, func(s models.Session) string { return newestFirst(s.LastSeenAt, s.ID) })
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "Sessions retrieved successfully", page)
}

// RevokeSession closes one session of the own account, also the current one.
// @Summary Close a session
// @Description The session stops at once, its access token too. 404 if the account has no such open session
// @Tags users
// @Produce json
// @Param session_id path string true "Session ID"
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/users/me/sessions/{session_id} [delete]
func (h *UserHandler) RevokeSession(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "session_id")
	if err != nil {
		return err
	}
	err = session.Revoke(c.Context(), authz.From(c).UserID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "Session not found")
	}
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "Session closed", nil)
}

// RevokeOtherSessions closes every session of the own account but the current one.
// @Summary Close the other sessions
// @Tags users
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/users/me/sessions [delete]
func (h *UserHandler) RevokeOtherSessions(c fiber.Ctx) error {
	principal := authz.From(c)
	if err := session.RevokeOthers(c.Context(), principal.UserID, principal.SessionID); err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "Other sessions closed", nil)
}
