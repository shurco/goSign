package services

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/notification"
)

// AuthMailer sends account emails: address verification, password reset and invitations.
type AuthMailer struct {
	notifications *notification.Service
	appURL        string
}

// NewAuthMailer creates a mailer whose links start with appURL, the public URL of the web app.
func NewAuthMailer(n *notification.Service, appURL string) *AuthMailer {
	return &AuthMailer{notifications: n, appURL: appURL}
}

// Ready reports whether email is configured and links can be built.
func (m *AuthMailer) Ready() bool {
	return m.appURL != "" && m.notifications.CanSend(models.NotificationTypeEmail)
}

// SendVerification sends the link that confirms the email address.
func (m *AuthMailer) SendVerification(email, token string) error {
	return m.send(email, token, "Verify your email address", fmt.Sprintf(`Open this link to verify your email address:

%s

The link is valid for 24 hours. If you did not create a goSign account, ignore this email.
`, m.appURL+"/auth/verify-email?token="+token))
}

// SendPasswordReset sends the link that lets the user choose a new password.
func (m *AuthMailer) SendPasswordReset(email, token string) error {
	return m.send(email, token, "Reset your password", fmt.Sprintf(`Open this link to choose a new password:

%s

The link is valid for 1 hour. If you did not ask for a new password, ignore this email.
`, m.appURL+"/auth/password/reset?token="+token))
}

// SendInvitation sends the link that lets the person enter the organization.
func (m *AuthMailer) SendInvitation(email, orgName, token string) error {
	return m.send(email, token, "Invitation to "+orgName, fmt.Sprintf(`You are invited to work in the organization "%s" in goSign. Open this link to accept:

%s

The link is valid for 7 days. If you did not expect this invitation, ignore this email.
`, orgName, m.appURL+"/invite/"+token))
}

// softLineBreak is where quoted-printable splits a long line, also as %q writes it.
var softLineBreak = regexp.MustCompile(`=(\r|\n|\\r|\\n)+`)

// send emails plain text. The body has a link with the token.
func (m *AuthMailer) send(email, token, subject, body string) error {
	if !m.Ready() {
		return errors.New("email is not configured")
	}

	err := m.notifications.Send(&models.Notification{
		Type:      models.NotificationTypeEmail,
		Recipient: email,
		Subject:   subject,
		Body:      body,
	})
	if err != nil {
		// A mail server may quote the message in its reply, and callers log the error.
		reply := softLineBreak.ReplaceAllString(err.Error(), "")
		return errors.New(strings.ReplaceAll(reply, token, "[token]"))
	}
	return nil
}
