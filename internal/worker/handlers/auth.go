package handlers

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/queries"
)

// The texts of the emails name these times too.
const (
	verificationTokenTTL  = 24 * time.Hour
	passwordResetTokenTTL = time.Hour
)

// The emails below carry a token that every attempt makes anew, right before it sends the email.
// They get no Message-ID from the job: a mailbox that drops the second email of two with one ID
// would keep the one whose link is dead.

func verifyEmail(ctx context.Context, _ jobs.Job, p jobs.VerifyEmail) error {
	user, err := queries.DB.GetUserByID(ctx, p.UserID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && user.EmailVerified {
		return nil
	}
	if err != nil {
		return err
	}
	token, err := queries.DB.CreateEmailVerificationToken(ctx, user.ID, verificationTokenTTL)
	if err != nil {
		return err
	}
	if err := sendLink(ctx, "verify_email", user, "/auth/verify-email?token="+token); err != nil {
		return undo(ctx, err, func(ctx context.Context) error { return queries.DB.MarkEmailVerificationTokenAsUsed(ctx, token) })
	}
	return nil
}

// passwordReset is the only place that looks for the user, so that neither the answer of the
// request nor its time tells who has an account. An unknown address leaves no word in the log.
func passwordReset(ctx context.Context, _ jobs.Job, p jobs.PasswordReset) error {
	user, err := queries.DB.GetUserByEmail(ctx, p.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	token, err := queries.DB.CreatePasswordResetToken(ctx, user.ID, passwordResetTokenTTL)
	if err != nil {
		return err
	}
	if err := sendLink(ctx, "password_reset", user, "/auth/password/reset?token="+token); err != nil {
		return undo(ctx, err, func(ctx context.Context) error { return queries.DB.MarkPasswordResetTokenAsUsed(ctx, token) })
	}
	return nil
}

func sendLink(ctx context.Context, template string, user *queries.UserRecord, path string) error {
	return mail.Send(ctx, template, user.Locale, user.Email, mail.Vars{Data: map[string]any{"Link": config.Data().AppLink(path)}})
}

func invite(ctx context.Context, _ jobs.Job, p jobs.Invite) error {
	link, err := queries.DB.RenewInvitationToken(ctx, p.InvitationID)
	if errors.Is(err, queries.ErrInvitationInvalid) {
		return nil
	}
	if err != nil {
		return err
	}
	err = mail.Send(ctx, "org_invite", link.Locale, link.Email, mail.Vars{Data: map[string]any{
		"OrganizationName": link.OrganizationName,
		"Link":             config.Data().AppLink("/invite/" + link.Token),
	}})
	if err != nil {
		return undo(ctx, err, func(ctx context.Context) error { return queries.DB.UndoInvitationToken(ctx, p.InvitationID, link) })
	}
	return nil
}

// undo takes back the token of an email that was not sent, also when the time of the job is over.
func undo(ctx context.Context, sendErr error, takeBack func(context.Context) error) error {
	return errors.Join(sendErr, takeBack(context.WithoutCancel(ctx)))
}
