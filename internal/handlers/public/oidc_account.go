package handlers

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/oidc"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/logging"
)

var (
	// errOIDCEmailUnverified: an account has the address, and the provider has not confirmed it.
	errOIDCEmailUnverified = errors.New("the provider has not confirmed the address of an account")
	// errOIDCInvitationRequired: nobody may be created for the address without an invitation.
	errOIDCInvitationRequired = errors.New("the person has no account and may not be created without an invitation")
)

// oidcUser finds who the provider has named. A person is known by the issuer and the subject. The
// first time they are linked to the account with their address, or get a new one. Both need an
// address that the provider has confirmed, or that the administrator trusts.
func oidcUser(ctx context.Context, settings oidc.Settings, identity oidc.Identity) (*queries.UserRecord, error) {
	user, err := queries.DB.UserByIdentity(ctx, identity.Issuer, identity.Subject)
	if err == nil {
		if identity.Email != "" { // for the page that shows the link
			err = queries.DB.LinkIdentity(ctx, user.ID, identity.Issuer, identity.Subject, identity.Email, nil)
		}
		return user, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if identity.Email == "" {
		return nil, errors.New("the ID token has no email")
	}
	verified := identity.EmailVerified || settings.TrustEmail

	existing, err := queries.DB.GetUserByEmail(ctx, identity.Email)
	switch {
	case err == nil && !verified:
		return nil, errOIDCEmailUnverified
	case err == nil:
		// The owner of the account is told: the link stays when the password changes.
		if err := queries.DB.LinkIdentity(ctx, existing.ID, identity.Issuer, identity.Subject, identity.Email, notice(ctx, existing.ID, "sign_in_linked")); err != nil {
			return nil, err
		}
		logging.Log.Info().Str("user_id", existing.ID).Msg("Account linked to the sign-in provider")
		return queries.DB.GetUserByID(ctx, existing.ID) // the link may have taken the password
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, err
	case !verified:
		return nil, errors.New("the provider has not confirmed the address of a new person")
	}
	return newOIDCUser(ctx, settings, identity)
}

// newOIDCUser creates the account of a person from an allowed domain, who enters the organization of
// the settings, or of one whom an organization invites: they accept the invitation from its link.
func newOIDCUser(ctx context.Context, settings oidc.Settings, identity oidc.Identity) (*queries.UserRecord, error) {
	user := queries.IdentityUser{
		Issuer: identity.Issuer, Subject: identity.Subject, Email: identity.Email,
		FirstName: identity.FirstName, LastName: identity.LastName,
	}
	if settings.AutoCreate && settings.AllowsDomain(identity.Email) {
		user.Organization, user.Role = settings.OrganizationID, settings.DefaultRole
	} else {
		invited, err := queries.NewOrganizationQueries(queries.DB.Pool).HasOpenInvitation(ctx, identity.Email)
		if err != nil {
			return nil, err
		}
		if !invited {
			return nil, errOIDCInvitationRequired
		}
		user.NeedsInvitation = true
	}
	created, err := queries.DB.CreateIdentityUser(ctx, user)
	if errors.Is(err, queries.ErrInvitationInvalid) {
		return nil, errOIDCInvitationRequired // revoked since the check above
	}
	if err == nil {
		logging.Log.Info().Str("user_id", created.ID).Msg("Account created by the sign-in provider")
	}
	return created, err
}
