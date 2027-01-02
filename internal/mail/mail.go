package mail

import (
	"context"
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/config"
	filestore "github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

var errNotConfigured = webutil.NewError(fiber.StatusServiceUnavailable, webutil.CodeEmailNotConfigured, "Email is not configured. Contact the administrator.")

// Vars is what an email is about.
type Vars struct {
	// ID is the one of Message: the same for every attempt to send this email. Empty: a random one.
	ID string
	// OrgID is the organization that sends the email. The emails for signing in need none.
	OrgID string
	// Data has texts for the variables of the email. Links start with FIRMISTO_APP_URL, never with
	// an address from a request.
	Data map[string]any
	// ReplyTo is the address of the person who has sent the document. The one of the brand goes
	// before it.
	ReplyTo string
	// Files reads the logo of the brand. Without it an email shows the name.
	Files *filestore.Store
}

// Ready tells whether emails can be sent and their links lead to the app. An error means that nobody
// knows: the settings could not be read. For a password it is queries.ErrSecretUnreadable.
func Ready(ctx context.Context) (bool, error) {
	server, err := smtpSettings(ctx)
	if errors.Is(err, ErrIncomplete) {
		return false, nil
	}
	return err == nil && server.Validate() == nil && config.Data().AppURL != "", err
}

// Require gives the answer to a request that needs an email while the server cannot send one: 503.
// The administrator can correct that, also a password that cannot be read. If nobody knows because
// the database does not answer, the error becomes a 500.
func Require(ctx context.Context) error {
	ready, err := Ready(ctx)
	if err != nil && !errors.Is(err, queries.ErrSecretUnreadable) {
		return err
	}
	if !ready {
		return errNotConfigured
	}
	return nil
}

// Reach connects and signs in to the mail server of the settings as Send does, and sends nothing.
func Reach(ctx context.Context) error {
	server, err := smtpSettings(ctx)
	if err != nil {
		return err
	}
	return server.reach(ctx)
}

// Send writes one of Names in the language of the recipient and sends it. An empty locale is the
// language of the organization. An email of an organization comes from the address of the server,
// with the name and the reply address of its brand. If a repetition cannot help, the error is an
// *Error with Permanent. The errors of SMTPConfig.Send come unchanged.
func Send(ctx context.Context, name, locale, to string, vars Vars) error {
	m, sender, err := write(ctx, name, locale, vars)
	if err != nil {
		return err
	}
	server, err := smtpSettings(ctx)
	if err != nil {
		return err
	}
	// A name with a line break or a disguise is not taken: the email goes with the name of the server.
	if sender != "" && !webutil.UnsafeName(sender) {
		server.FromName = sender
	}
	m.ID, m.To, m.Text = vars.ID, to, plainText(m.HTML)
	return server.Send(ctx, m)
}

// smtpSettings reads the settings for every email: another process may have changed them.
func smtpSettings(ctx context.Context) (SMTPConfig, error) {
	setting, err := queries.DB.GetGlobalSetting(ctx, "smtp")
	unreadable := errors.Is(err, queries.ErrSecretUnreadable)
	if err != nil && !unreadable && !errors.Is(err, pgx.ErrNoRows) {
		return SMTPConfig{}, fmt.Errorf("mail: %w", err)
	}
	if utils.GetStringFromMap(setting, "provider", "smtp") != "smtp" {
		return SMTPConfig{}, &Error{Stage: StageSettings, Answer: ErrIncomplete.Error(), err: ErrIncomplete}
	}
	server := SMTPFromSettings(setting)
	if unreadable && server.Validate() != nil { // a server without a sign-in needs no password
		return SMTPConfig{}, fmt.Errorf("mail: %w", err)
	}
	return server, nil
}
