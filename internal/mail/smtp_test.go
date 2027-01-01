//go:debug x509usefallbackroots=1

package mail

import (
	"encoding/base64"
	"errors"
	"mime"
	netmail "net/mail"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

const (
	testUser = "robot"
	testPass = "s3cret-Passw0rd"
)

var testMessage = Message{To: "to@example.com", Subject: "Hello", Text: "plain text", HTML: "<p>rich text</p>"}

// configFor returns the settings that fit the server.
func configFor(s *testutil.SMTPServer) SMTPConfig {
	config := SMTPConfig{
		Host: "127.0.0.1", Port: s.Port, TLS: s.TLS, Auth: AuthNone,
		FromEmail: "from@example.com", FromName: `Firmisto "Привет"`,
	}
	if s.Auth != "" {
		config.Auth, config.User, config.Password = AuthPlain, testUser, testPass
	}
	return config
}

func startServer(t *testing.T, s *testutil.SMTPServer) *testutil.SMTPServer {
	t.Helper()
	s.User, s.Pass = testUser, testPass
	return testutil.StartSMTP(t, s)
}

// sendError is the failure of Send. Its text and everything in it must be free of the password.
func sendError(t *testing.T, err error) *Error {
	t.Helper()

	failure, ok := errors.AsType[*Error](err)
	if !ok {
		t.Fatalf("Send() = %v, want an *Error", err)
	}
	for cause := error(failure); cause != nil; cause = errors.Unwrap(cause) {
		assertNoPassword(t, cause.Error())
	}
	assertNoPassword(t, failure.Answer)
	return failure
}

func assertNoPassword(t *testing.T, text string) {
	t.Helper()

	for _, secret := range []string{
		testPass,
		base64.StdEncoding.EncodeToString([]byte(testPass)),
		base64.StdEncoding.EncodeToString([]byte("\x00" + testUser + "\x00" + testPass)),
	} {
		for _, part := range []string{secret, secret[:12]} {
			if strings.Contains(strings.ToLower(text), strings.ToLower(part)) {
				t.Errorf("%q has the password", text)
			}
		}
	}
}

func TestSMTP_Modes(t *testing.T) {
	tests := []struct {
		auth, offered, login string
	}{
		{AuthAuto, "PLAIN LOGIN", "PLAIN"},
		{AuthAuto, "CRAM-MD5 LOGIN", "LOGIN"},
		{AuthPlain, "LOGIN PLAIN", "PLAIN"},
		{AuthLogin, "PLAIN LOGIN", "LOGIN"},
		{AuthNone, "PLAIN LOGIN", ""},
		{AuthAuto, "", ""}, // no user and no password
	}
	for _, tlsMode := range []string{TLSStart, TLSImplicit, TLSNone} {
		for _, tt := range tests {
			t.Run(tlsMode+" "+tt.auth+" "+tt.offered, func(t *testing.T) {
				server := startServer(t, &testutil.SMTPServer{TLS: tlsMode, Auth: tt.offered})
				config := configFor(server)
				config.Auth = tt.auth

				err := config.Send(t.Context(), testMessage)
				if tlsMode == TLSNone && tt.login != "" {
					if !errors.Is(err, ErrAuthInsecure) || sendError(t, err).Permanent {
						t.Errorf("Send() = %v, want ErrAuthInsecure that is not permanent", err)
					}
					if commands := server.Commands(); len(commands) != 0 {
						t.Errorf("the server got %v, want no connection", commands)
					}
					return
				}
				if err != nil {
					t.Fatalf("Send() = %v", err)
				}
				mails := server.Mails()
				if len(mails) != 1 {
					t.Fatalf("mails = %+v, want one", mails)
				}
				got := mails[0]
				if got.Login != tt.login || got.Encrypted != (tlsMode != TLSNone) {
					t.Errorf("login %q, encrypted %t, want %q, %t", got.Login, got.Encrypted, tt.login, tlsMode != TLSNone)
				}
				if got.From != "from@example.com" || got.To != "to@example.com" {
					t.Errorf("envelope from %q to %q", got.From, got.To)
				}
				// Readers show the last part that they know, so HTML comes after the text.
				plain, html := strings.Index(got.Data, "plain text"), strings.Index(got.Data, "<p>rich text</p>")
				if plain < 0 || html < plain || !strings.Contains(got.Data, "Subject: Hello\n") {
					t.Errorf("message:\n%s", got.Data)
				}
			})
		}
	}
}

// Without the encryption that the settings ask for, nothing is sent: no password and no message.
func TestSMTP_NoDowngrade(t *testing.T) {
	tests := map[string]*testutil.SMTPServer{
		"STARTTLS is not offered":     {TLS: TLSNone},
		"STARTTLS is refused":         {TLS: TLSStart, Replies: map[string]string{"STARTTLS": "454 not now"}},
		"foreign certificate":         {TLS: TLSStart, Untrusted: true},
		"foreign certificate, TLS":    {TLS: TLSImplicit, Untrusted: true},
		"plain text on a TLS setting": {TLS: TLSNone},
	}
	for name, options := range tests {
		t.Run(name, func(t *testing.T) {
			options.Auth = "PLAIN LOGIN"
			server := startServer(t, options)
			config := configFor(server)
			if options.TLS == TLSNone {
				config.TLS = TLSStart
			}
			if name == "plain text on a TLS setting" {
				config.TLS = TLSImplicit
			}

			failure := sendError(t, config.Send(t.Context(), testMessage))
			if failure.Stage != StageTLS || failure.Permanent || failure.Answer == "" {
				t.Errorf("Send() = %+v, want a failure of TLS that a retry can fix", failure)
			}
			for _, command := range []string{"AUTH", "MAIL"} {
				if slices.Contains(server.Commands(), command) {
					t.Errorf("the server got %v, want no %s", server.Commands(), command)
				}
			}
		})
	}
}

func TestSMTP_HeaderInjection(t *testing.T) {
	for _, lineBreak := range []string{"\r\n", "\n", "\r"} {
		injected := "x" + lineBreak + "Bcc: victim@example.com"
		tests := map[string]struct {
			change    func(*SMTPConfig, *Message)
			permanent bool // the message is wrong, not the settings
		}{
			"subject":      {func(_ *SMTPConfig, m *Message) { m.Subject = injected }, true},
			"recipient":    {func(_ *SMTPConfig, m *Message) { m.To = "to@example.com" + lineBreak + "RCPT TO:<victim@example.com>" }, true},
			"name of it":   {func(_ *SMTPConfig, m *Message) { m.To = `"` + injected + `" <to@example.com>` }, true},
			"no recipient": {func(_ *SMTPConfig, m *Message) { m.To = "" }, true},
			"message ID":   {func(_ *SMTPConfig, m *Message) { m.ID = injected }, true},
			"sender":       {func(c *SMTPConfig, _ *Message) { c.FromEmail = "from@example.com" + lineBreak + "DATA" }, false},
			"sender name":  {func(c *SMTPConfig, _ *Message) { c.FromName = injected }, false},
			"server":       {func(c *SMTPConfig, _ *Message) { c.Host += lineBreak }, false},
		}
		for name, tt := range tests {
			t.Run(name, func(t *testing.T) {
				server := startServer(t, &testutil.SMTPServer{TLS: TLSNone})
				config, message := configFor(server), testMessage
				tt.change(&config, &message)

				if failure := sendError(t, config.Send(t.Context(), message)); failure.Stage != StageSettings || failure.Permanent != tt.permanent {
					t.Errorf("Send() = %v, permanent %t, want a refusal, permanent %t", failure, failure.Permanent, tt.permanent)
				}
				if commands := server.Commands(); len(commands) != 0 {
					t.Errorf("the server got %v, want no connection", commands)
				}
			})
		}
	}
}

func TestSMTP_Headers(t *testing.T) {
	server := startServer(t, &testutil.SMTPServer{TLS: TLSNone})
	send := func(m Message) *netmail.Message {
		t.Helper()
		if err := configFor(server).Send(t.Context(), m); err != nil {
			t.Fatalf("Send() = %v", err)
		}
		mails := server.Mails()
		data := mails[len(mails)-1].Data
		for line := range strings.Lines(data) {
			if len(line) > 999 { // 998 bytes and the end of the line, which is one byte here
				t.Errorf("a line has %d bytes", len(line))
			}
		}
		parsed, err := netmail.ReadMessage(strings.NewReader(data))
		if err != nil {
			t.Fatalf("read message: %v", err)
		}
		return parsed
	}
	subject := func(m *netmail.Message) string {
		t.Helper()
		decoded, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
		if err != nil {
			t.Fatalf("decode subject: %v", err)
		}
		return decoded
	}

	message := testMessage
	message.ID, message.Subject = "job-1", `Договор "№ 5" подписан, все стороны получили письмо с готовым документом`
	got := send(message)
	if from, err := got.Header.AddressList("From"); err != nil || len(from) != 1 || from[0].Name != `Firmisto "Привет"` || from[0].Address != "from@example.com" {
		t.Errorf("From = %v, %v", from, err)
	}
	if subject(got) != message.Subject {
		t.Errorf("Subject = %q, want %q", subject(got), message.Subject)
	}
	if id := got.Header.Get("Message-ID"); id != "<job-1@example.com>" {
		t.Errorf("Message-ID = %q, want the one of the message", id)
	}

	first, second := send(testMessage).Header.Get("Message-ID"), send(testMessage).Header.Get("Message-ID")
	if first == second || !strings.HasSuffix(first, "@example.com>") {
		t.Errorf("Message-ID = %q and %q, want a new one for each message", first, second)
	}

	message.Subject = strings.Repeat("x", 2000)
	if long := subject(send(message)); !strings.HasPrefix(long, "xxx") || !strings.HasSuffix(long, "…") {
		t.Errorf("long subject: %q, want it cut", long)
	}
}

func TestSMTP_MessageIDOfNonASCIIDomain(t *testing.T) {
	config := SMTPConfig{FromEmail: "robot@почта.рф"}
	msg, err := config.compose(Message{ID: "job-1", To: "to@example.com", Text: "text"})
	if err != nil {
		t.Fatalf("compose: %v", err)
	}
	if id := msg.GetMessageID(); id != "<job-1@firmisto>" {
		t.Errorf("Message-ID = %q, want one in ASCII", id)
	}
}
