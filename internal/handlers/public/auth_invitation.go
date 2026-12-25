package handlers

import (
	"context"
	"errors"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// invitationAccepted tells the sign-up page that the new user is in the organization. Any other
// value is the code of the error that accepting the invitation would answer with.
const invitationAccepted = "accepted"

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
