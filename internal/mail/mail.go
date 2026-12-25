package mail

import (
	"context"
	"fmt"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils"
)

// Vars is what an email is about.
type Vars struct {
	// ID is the one of Message: the same for every attempt to send this email. Empty: a random one.
	ID string
	// OrgID is the organization that sends the email. The emails for signing in need none.
	OrgID string
	// Data has texts for the variables of the email. Links start with GOSIGN_APP_URL, never with
	// an address from a request.
	Data map[string]any
}

// Ready tells whether emails can be sent and their links lead to the app.
func Ready(ctx context.Context) bool {
	server, err := smtpSettings(ctx)
	return err == nil && server.Validate() == nil && config.Data().AppURL != ""
}

// Send writes one of Names in the language of the recipient and sends it. An empty locale is the
// language of the organization. If a repetition cannot help, the error is an *Error with
// Permanent. The errors of SMTPConfig.Send come unchanged.
func Send(ctx context.Context, name, locale, to string, vars Vars) error {
	subject, html, err := write(ctx, name, locale, vars)
	if err != nil {
		return err
	}
	server, err := smtpSettings(ctx)
	if err != nil {
		return err
	}
	return server.Send(ctx, Message{ID: vars.ID, To: to, Subject: subject, Text: plainText(html), HTML: html})
}

// smtpSettings reads the settings for every email: another process may have changed them.
func smtpSettings(ctx context.Context) (SMTPConfig, error) {
	// A password that cannot be read is empty here, and a server without a sign-in needs none.
	settings, err := queries.DB.GetAllGlobalSettings(ctx)
	if err != nil {
		return SMTPConfig{}, fmt.Errorf("mail: %w", err)
	}
	if utils.GetStringFromMap(settings["smtp"], "provider", "smtp") != "smtp" {
		return SMTPConfig{}, &Error{Stage: StageSettings, Answer: ErrIncomplete.Error(), err: ErrIncomplete}
	}
	return SMTPFromSettings(settings["smtp"]), nil
}
