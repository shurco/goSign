package handlers

import (
	"context"
	"errors"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// invitationAccepted tells the sign-up page that the new user is in the organization. Any other
// value is the code of the error that accepting the invitation would answer with.
const invitationAccepted = "accepted"

var errInvitationGone = webutil.NewError(fiber.StatusForbidden, webutil.CodeInvitationInvalid, "The invitation no longer works")

// requireJoined undoes the sign-up on a server with closed registration if the invitation has stopped
// working since it was checked: nothing else lets the person in.
func requireJoined(_ context.Context, _ queries.Querier, user *queries.UserRecord) error {
	if !user.EmailVerified { // accepting the invitation verifies the address
		return errInvitationGone
	}
	return nil
}

// checkInvitation tells what a sign-up with the address does to the invitation; an empty string
// if there is no token.
func checkInvitation(ctx context.Context, token, email string) (string, error) {
	if token == "" {
		return "", nil
	}
	switch err := queries.DB.CheckOrganizationInvitation(ctx, token, email); {
	case errors.Is(err, queries.ErrInvitationInvalid):
		return webutil.CodeInvitationInvalid, nil
	case errors.Is(err, queries.ErrInvitationEmailMismatch):
		return webutil.CodeInvitationEmailMismatch, nil
	case err != nil:
		return "", err
	}
	return invitationAccepted, nil
}
