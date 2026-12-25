package handlers

import (
	"context"
	"time"

	"github.com/shurco/gosign/internal/handlers/requires"
	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/queries"
)

// enqueueVerification puts the email with the link that verifies the address of the user into the
// queue, unless it is verified.
func enqueueVerification(ctx context.Context, q queries.Querier, user *queries.UserRecord) error {
	if user.EmailVerified {
		return nil
	}
	return jobs.Enqueue(ctx, q, jobs.KindVerifyEmail, jobs.VerifyEmail{UserID: user.ID}, time.Time{})
}

// resendVerification asks for another email. The queue sends one a minute at most.
func resendVerification(ctx context.Context, user *queries.UserRecord) error {
	if err := requires.Email(ctx); err != nil {
		return err
	}
	return enqueueVerification(ctx, queries.DB.Pool, user)
}
