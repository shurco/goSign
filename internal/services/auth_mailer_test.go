package services

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/wneessen/go-mail"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/notification"
)

type stubEmailProvider struct {
	sent *models.Notification
	fail bool
}

func (p *stubEmailProvider) Type() models.NotificationType { return models.NotificationTypeEmail }

func (p *stubEmailProvider) Send(_ context.Context, n *models.Notification) error {
	p.sent = n
	if p.fail {
		// A server quotes the message as it was sent, and textproto quotes the server.
		m := mail.NewMsg()
		m.SetBodyString(mail.TypeTextPlain, n.Body)
		var sent strings.Builder
		if _, err := m.WriteTo(&sent); err != nil {
			return err
		}
		lines := strings.ReplaceAll(sent.String(), "\r\n", "\n")
		return fmt.Errorf("554 rejected: %s %s %s %q %q", n.Body, sent.String(), lines, sent.String(), lines)
	}
	return nil
}

func newTestAuthMailer(appURL string) (*AuthMailer, *stubEmailProvider) {
	provider := &stubEmailProvider{}
	service := notification.NewService()
	service.RegisterProvider(provider)
	return NewAuthMailer(service, appURL), provider
}

func TestAuthMailer(t *testing.T) {
	const appURL = "https://app.example.com"
	token := strings.Repeat("0123456789abcdef", 4) // the link is too long for one line of the email

	tests := []struct {
		name     string
		send     func(m *AuthMailer, email, token string) error
		wantLink string
	}{
		{"verification", (*AuthMailer).SendVerification, appURL + "/auth/verify-email?token=" + token},
		{"password reset", (*AuthMailer).SendPasswordReset, appURL + "/auth/password/reset?token=" + token},
		{"invitation", func(m *AuthMailer, email, token string) error {
			return m.SendInvitation(email, "100% Acme", token)
		}, appURL + "/invite/" + token},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mailer, provider := newTestAuthMailer(appURL)
			if !mailer.Ready() {
				t.Fatal("Ready() = false, want true")
			}
			if err := tt.send(mailer, "user@example.com", token); err != nil {
				t.Fatalf("send: %v", err)
			}
			if provider.sent.Recipient != "user@example.com" || provider.sent.Subject == "" {
				t.Errorf("recipient = %q, subject = %q", provider.sent.Recipient, provider.sent.Subject)
			}
			if strings.Contains(provider.sent.Body, "%!") {
				t.Errorf("body = %s", provider.sent.Body)
			}
			// Fields splits on white space, so this compares the whole link.
			var links []string
			for _, word := range strings.Fields(provider.sent.Body) {
				if strings.HasPrefix(word, "http") {
					links = append(links, word)
				}
			}
			if len(links) != 1 || links[0] != tt.wantLink {
				t.Errorf("links = %q, want only %q", links, tt.wantLink)
			}

			provider.fail = true
			err := tt.send(mailer, "user@example.com", token)
			if err == nil || !strings.Contains(err.Error(), "554 rejected") {
				t.Fatalf("err = %v, want the server reply", err)
			}
			for _, part := range []string{token[:32], token[32:], token[len(token)-8:]} {
				if strings.Contains(err.Error(), part) {
					t.Errorf("error contains %q of the token: %v", part, err)
				}
			}

			mailer, provider = newTestAuthMailer("")
			if mailer.Ready() {
				t.Error("Ready() = true without an app URL")
			}
			if err := tt.send(mailer, "user@example.com", token); err == nil || provider.sent != nil {
				t.Errorf("without an app URL: err = %v, sent = %v", err, provider.sent)
			}
		})
	}
}

func TestAuthMailer_NoEmailProvider(t *testing.T) {
	mailer := NewAuthMailer(notification.NewService(), "https://app.example.com")

	if mailer.Ready() {
		t.Error("Ready() = true without an email provider")
	}
}
