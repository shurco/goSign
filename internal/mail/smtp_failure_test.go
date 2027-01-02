package mail

import (
	"context"
	"encoding/base64"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/netguard"
)

func TestSMTP_Failures(t *testing.T) {
	tests := []struct {
		name      string
		replies   map[string]string
		stage     Stage
		permanent bool
		answer    string // empty: the message is delivered
	}{
		{"recipient refused", map[string]string{"RCPT": "550 5.1.1 no such user"}, StageSend, true, "550 5.1.1 no such user"},
		{"recipient refused for now", map[string]string{"RCPT": "450 4.2.1 greylisted"}, StageSend, false, "450 4.2.1 greylisted"},
		{"sender refused", map[string]string{"MAIL": "553 not yours"}, StageSend, false, "553 not yours"}, // from_email is a setting
		{"message refused", map[string]string{"END": "554 spam"}, StageSend, true, "554 spam"},
		{"sign-in is missing", map[string]string{"MAIL": "530 5.7.0 authentication required"}, StageSend, false, "530 5.7.0 authentication required"},
		{"sign-in is not valid", map[string]string{"MAIL": "535 5.7.8 sign in again"}, StageSend, false, "535 5.7.8 sign in again"},
		{"encryption is missing", map[string]string{"RCPT": "538 5.7.11 encryption required"}, StageSend, false, "538 5.7.11 encryption required"},
		{"no space for the message", map[string]string{"DATA": "452 full"}, StageSend, false, "452 full"},
		{"dropped after the message", map[string]string{"END": ""}, StageSend, false, "the server closed the connection"},
		{"wrong password", map[string]string{"AUTH": "535 5.7.8 bad credentials"}, StageLogin, false, "535 5.7.8 bad credentials"},
		{"sign-in is not possible now", map[string]string{"AUTH": "454 later"}, StageLogin, false, "454 later"},
		{"closed for all", map[string]string{"CONNECT": "554 no service"}, StageConnect, false, "554 no service"},
		{"not SMTP", map[string]string{"CONNECT": "HTTP/1.1 400 Bad Request"}, StageConnect, false, "the server does not speak SMTP"},
		{"dropped at once", map[string]string{"CONNECT": ""}, StageConnect, false, "the server closed the connection"},
		{"long answer with control characters", map[string]string{"RCPT": "550-a\x1b[31mb\x00\r\n550 " + strings.Repeat("ю", 1000)}, StageSend, true,
			"550 a [31mb " + strings.Repeat("ю", maxAnswer-12) + "…"},

		{"QUIT fails after the delivery", map[string]string{"QUIT": "554 no"}, "", false, ""},
		{"dropped after the delivery", map[string]string{"QUIT": ""}, "", false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := startServer(t, &testutil.SMTPServer{TLS: TLSStart, Auth: "PLAIN", Replies: tt.replies})

			err := configFor(server).Send(t.Context(), testMessage)
			if tt.answer == "" {
				if err != nil || len(server.Mails()) != 1 {
					t.Errorf("Send() = %v, %d mails, want a delivery", err, len(server.Mails()))
				}
				return
			}
			failure := sendError(t, err)
			if failure.Stage != tt.stage || failure.Permanent != tt.permanent || failure.Answer != tt.answer {
				t.Errorf("Send() = %s, permanent %t, %q, want %s, permanent %t, %q", failure.Stage, failure.Permanent, failure.Answer, tt.stage, tt.permanent, tt.answer)
			}
			// The answer can quote the message with its links, and the text of the error is logged and stored.
			if _, words, ok := strings.Cut(tt.answer, " "); ok && tt.answer[0] < 'a' && strings.Contains(err.Error(), words) {
				t.Errorf("Error() = %q, want it without the answer", err)
			}
		})
	}
}

func TestSMTP_Unreachable(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	config := SMTPConfig{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, TLS: TLSNone, Auth: AuthNone, FromEmail: "from@example.com"}
	_ = listener.Close()

	failure := sendError(t, config.Send(t.Context(), testMessage))
	if failure.Stage != StageConnect || failure.Permanent || !strings.Contains(failure.Answer, "refused") {
		t.Errorf("closed port: %+v, want a failure that a retry can fix", failure)
	}

	config.Host = "169.254.169.254"
	err = config.Send(t.Context(), testMessage)
	if failure := sendError(t, err); failure.Stage != StageConnect || failure.Permanent || !errors.Is(err, netguard.ErrForbidden) {
		t.Errorf("metadata of a cloud: %v, permanent %t, want ErrForbidden that is not permanent", failure, failure.Permanent)
	}
}

// A server that repeats what it got does not give the password to a log or a page.
func TestSMTP_PasswordHidden(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("\x00" + testUser + "\x00" + testPass))
	for _, reply := range []string{
		"535 bad command: AUTH PLAIN {auth}",
		"535-bad\r\n535 <{auth}>",
		"535 password " + testPass + " is wrong",
		"535 cut: " + encoded[:20],
		"535 cut: x=" + encoded[8:30] + ".",
		"535-" + encoded[:16] + "\r\n535 " + encoded[16:],
		"535 " + strings.ToLower(encoded),
	} {
		for _, auth := range []string{AuthPlain, AuthLogin} {
			server := startServer(t, &testutil.SMTPServer{TLS: TLSImplicit, Auth: "PLAIN LOGIN", Replies: map[string]string{"AUTH": reply}})
			config := configFor(server)
			config.Auth = auth
			if failure := sendError(t, config.Send(t.Context(), testMessage)); !strings.HasPrefix(failure.Answer, "535 ") || !strings.Contains(failure.Answer, "***") {
				t.Errorf("%s, %q: answer %q, want it with *** for the password", auth, reply, failure.Answer)
			}
		}
	}
}

// The end of the context stops the exchange wherever the server falls silent.
func TestSMTP_SilentServer(t *testing.T) {
	for _, command := range []string{"CONNECT", "EHLO", "STARTTLS", "AUTH", "MAIL", "DATA", "END", "TLS"} {
		t.Run(command, func(t *testing.T) {
			options := &testutil.SMTPServer{TLS: TLSStart, Auth: "PLAIN", SilentAt: command}
			if command == "TLS" {
				options.TLS = TLSImplicit
			}
			server := startServer(t, options)
			ctx, cancel := context.WithCancel(t.Context())
			go func() {
				<-server.Silent
				cancel()
			}()

			err := configFor(server).Send(ctx, testMessage)
			if failure := sendError(t, err); failure.Permanent || !errors.Is(err, context.Canceled) {
				t.Errorf("Send() = %+v, want a failure that a retry can fix", failure)
			}
		})
	}
}
