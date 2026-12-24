package services

import (
	"errors"
	"fmt"
	"strings"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/notification"
)

// AuthMailer sends account emails: address verification and password reset.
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
	return m.send(email, token, "/auth/verify-email", "Verify your email address",
		`Open this link to verify your email address:

%s

The link is valid for 24 hours. If you did not create a goSign account, ignore this email.
`)
}

// SendPasswordReset sends the link that lets the user choose a new password.
func (m *AuthMailer) SendPasswordReset(email, token string) error {
	return m.send(email, token, "/auth/password/reset", "Reset your password",
		`Open this link to choose a new password:

%s

The link is valid for 1 hour. If you did not ask for a new password, ignore this email.
`)
}

// send emails plain text; bodyFormat has one %s for the link.
func (m *AuthMailer) send(email, token, path, subject, bodyFormat string) error {
	if !m.Ready() {
		return errors.New("email is not configured")
	}

	err := m.notifications.Send(&models.Notification{
		Type:      models.NotificationTypeEmail,
		Recipient: email,
		Subject:   subject,
		Body:      fmt.Sprintf(bodyFormat, m.appURL+path+"?token="+token),
	})
	if err != nil {
		// A mail server may quote the message in its reply, and callers log the error.
		return errors.New(strings.ReplaceAll(err.Error(), token, "[token]"))
	}
	return nil
}
