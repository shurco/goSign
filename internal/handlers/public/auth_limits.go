package handlers

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/logging"
)

// The limits that need the email address of the request. Those for a client are at the routes.
var (
	// Wrong passwords and 2FA codes for one address, from one client and from all of them. A
	// stranger can use up the second for somebody else, so it is five times higher: no client
	// reaches it alone.
	failuresPerClient  = middleware.Limit{Name: "signin_failed_client", Max: 10, Window: 15 * time.Minute}
	failuresPerAccount = middleware.Limit{Name: "signin_failed", Max: 50, Window: time.Hour}

	// Wrong codes of one user in a day before they get an email about it: as many as end a challenge.
	wrongCodesPerUser = middleware.Limit{Name: "2fa_wrong_codes", Max: challengeTries - 1, Window: 24 * time.Hour}

	// Emails to one address.
	resetsPerAddress        = middleware.Limit{Name: "mail_reset", Max: 5, Window: time.Hour}
	verificationsPerAddress = middleware.Limit{Name: "mail_verify", Max: 5, Window: time.Hour}
)

func clientKey(c fiber.Ctx, email string) string {
	return middleware.EmailKey(email) + ":" + middleware.ClientNetwork(c)
}

// takeAttempt counts a sign-in as failed before the password is checked. Counting only afterwards
// would let many guesses through at the same moment. It does the same for an address that no account
// has.
func takeAttempt(c fiber.Ctx, email string) error {
	if err := failuresPerClient.Take(c, clientKey(c, email)); err != nil {
		return err
	}
	wait := failuresPerAccount.Count(c.Context(), middleware.EmailKey(email))
	if wait == 0 {
		return nil
	}

	// Strangers must not keep the user out for as long as they go on.
	known, err := queries.DB.HasSignedInFrom(c.Context(), email, middleware.ClientNetwork(c))
	if err != nil {
		logging.Log.Err(err).Msg("Failed to look for an earlier sign-in")
	}
	if known {
		return nil
	}
	return middleware.TooManyRequests(c, wait)
}

// giveAttemptBack takes the attempt off again: neither the password nor the code was wrong.
func giveAttemptBack(c fiber.Ctx, email string) {
	failuresPerClient.GiveBack(c.Context(), clientKey(c, email))
	failuresPerAccount.GiveBack(c.Context(), middleware.EmailKey(email))
}

// forgetFailures lets the user sign in at once after a password reset.
func forgetFailures(c fiber.Ctx, userID string) {
	user, err := queries.DB.GetUserByID(c.Context(), userID)
	if err != nil {
		logging.Log.Err(err).Str("user_id", userID).Msg("Failed to forget the failed sign-ins")
		return
	}
	failuresPerClient.Reset(c.Context(), clientKey(c, user.Email))
	failuresPerAccount.Reset(c.Context(), middleware.EmailKey(user.Email))
}
