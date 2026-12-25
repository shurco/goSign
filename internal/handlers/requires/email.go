// Package requires has the conditions that several handlers check before they start.
package requires

import (
	"context"
	"errors"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

var errEmailNotConfigured = webutil.NewError(fiber.StatusServiceUnavailable, webutil.CodeEmailNotConfigured, "Email is not configured. Contact the administrator.")

// Email gives the answer to a request that needs an email while the server cannot send one: 503.
// The administrator can correct that, also a password that cannot be read. If nobody knows because
// the database does not answer, the error becomes a 500.
func Email(ctx context.Context) error {
	ready, err := mail.Ready(ctx)
	if err != nil && !errors.Is(err, queries.ErrSecretUnreadable) {
		return err
	}
	if !ready {
		return errEmailNotConfigured
	}
	return nil
}
