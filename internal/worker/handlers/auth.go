package handlers

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/queries"
)

// The texts of the emails name these times too. See also queries.EmailChangeTTL.
const (
	verificationTokenTTL  = 24 * time.Hour
	passwordResetTokenTTL = time.Hour
)

// The emails below carry a token that every attempt makes anew, right before it sends the email.
// It is in the fragment of the link, which a browser never sends, so no server can log it.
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
	if err := sendLink(ctx, "verify_email", user, "/auth/verify-email#token="+token); err != nil {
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
	takeBack := func(ctx context.Context) error { return queries.DB.MarkPasswordResetTokenAsUsed(ctx, token) }
	// The address may have changed since the search above. A change after this line uses the token up.
	current, err := queries.DB.GetUserByID(ctx, user.ID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && current.Email != user.Email {
		return takeBack(ctx)
	}
	if err != nil {
		return undo(ctx, err, takeBack)
	}
	if err := sendLink(ctx, "password_reset", user, "/auth/password/reset#token="+token); err != nil {
		return undo(ctx, err, takeBack)
	}
	return nil
}

func sendLink(ctx context.Context, template string, user *queries.UserRecord, path string) error {
	return mail.Send(ctx, template, user.Locale, user.Email, mail.Vars{Data: map[string]any{"Link": config.Data().AppLink(path)}})
}

// changeEmail is the only place that looks whether the new address is free, so that the request does
// not tell who has an account.
func changeEmail(ctx context.Context, _ jobs.Job, p jobs.ChangeEmail) error {
	link, err := queries.DB.RenewEmailChangeToken(ctx, p.RequestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	err = mail.Send(ctx, "change_email", link.Locale, link.NewEmail, mail.Vars{Data: map[string]any{
		"NewEmail": link.NewEmail,
		"Link":     config.Data().AppLink("/auth/change-email#token=" + link.Token),
	}})
	if err != nil {
		return undo(ctx, err, func(ctx context.Context) error { return queries.DB.UndoEmailChangeToken(ctx, p.RequestID, link) })
	}
	return nil
}

// securityNotice goes to the address that the user has now.
func securityNotice(ctx context.Context, job jobs.Job, p jobs.SecurityNotice) error {
	user, err := queries.DB.GetUserByID(ctx, p.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return mail.Send(ctx, p.Template, user.Locale, user.Email, mail.Vars{ID: job.ID})
}

// emailChanged sends no link: whoever reads the old mailbox may be the reason for the change.
func emailChanged(ctx context.Context, job jobs.Job, p jobs.EmailChanged) error {
	return mail.Send(ctx, "email_changed", p.Locale, p.Email, mail.Vars{ID: job.ID})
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
		"Link":             config.Data().AppLink("/invite#token=" + link.Token),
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
