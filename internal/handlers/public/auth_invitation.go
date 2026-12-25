package handlers

import (
	"context"
	"errors"
	"strings"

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
	details, err := queries.DB.GetOrganizationInvitation(ctx, token)
	switch {
	case errors.Is(err, queries.ErrInvitationInvalid):
		return webutil.CodeInvitationInvalid, nil
	case err != nil:
		return "", err
	case !strings.EqualFold(details.Email, email):
		return webutil.CodeInvitationEmailMismatch, nil
	}
	return invitationAccepted, nil
}
