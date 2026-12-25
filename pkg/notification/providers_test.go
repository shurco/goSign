package notification

import (
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
)

func TestEmailProvider_Send(t *testing.T) {
	server := testutil.StartSMTP(t, &testutil.SMTPServer{TLS: mail.TLSNone})
	provider := NewEmailProvider(mail.SMTPConfig{
		Host: "127.0.0.1", Port: server.Port, TLS: mail.TLSNone, Auth: mail.AuthNone, FromEmail: "from@example.com",
	})
	if !provider.Enabled() {
		t.Error("a server without encryption and sign-in is not enabled")
	}

	err := provider.Send(t.Context(), &models.Notification{
		Recipient: "to@example.com", Subject: "Hello", Body: "plain text", Context: map[string]any{"html": "<p>rich text</p>"},
	})
	if err != nil {
		t.Fatalf("Send() = %v", err)
	}
	mails := server.Mails()
	if len(mails) != 1 || mails[0].To != "to@example.com" {
		t.Fatalf("mails = %+v, want one to to@example.com", mails)
	}
	for _, part := range []string{"Subject: Hello\n", "plain text", "<p>rich text</p>"} {
		if !strings.Contains(mails[0].Data, part) {
			t.Errorf("message:\n%s\nwant %q in it", mails[0].Data, part)
		}
	}
}
