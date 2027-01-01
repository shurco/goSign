package handlers

import (
	"context"
	"time"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
)

// enqueueVerification puts the email with the link that verifies the address of the user into the
// queue, unless it is verified.
func enqueueVerification(ctx context.Context, q queries.Querier, user *queries.UserRecord) error {
	if user.EmailVerified {
		return nil
	}
	return jobs.Enqueue(ctx, q, jobs.KindVerifyEmail, jobs.VerifyEmail{UserID: user.ID}, time.Time{})
}
