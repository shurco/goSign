//go:debug x509usefallbackroots=1

package mail

import (
	"context"
	"encoding/base64"
	"errors"
	"mime"
	"net"
	netmail "net/mail"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/netguard"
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
		FromEmail: "from@example.com", FromName: `goSign "Привет"`,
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
	if from, err := got.Header.AddressList("From"); err != nil || len(from) != 1 || from[0].Name != `goSign "Привет"` || from[0].Address != "from@example.com" {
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

func TestSMTPConfig_SameServer(t *testing.T) {
	saved := SMTPFromSettings(map[string]any{"smtp_host": "Mail.example", "smtp_pass": "p"})
	for _, tt := range []struct {
		value map[string]any
		want  bool
	}{
		{map[string]any{"smtp_host": "mail.EXAMPLE", "smtp_port": "1025", "smtp_tls": "tls", "smtp_user": "other"}, true},
		{map[string]any{"smtp_host": "mail.example", "smtp_port": "587"}, false},
		{map[string]any{"smtp_host": "mail.example.org"}, false},
	} {
		if got := saved.SameServer(SMTPFromSettings(tt.value)); got != tt.want {
			t.Errorf("SameServer(%v) = %t, want %t", tt.value, got, tt.want)
		}
	}
}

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

func TestSMTPConfig_Validate(t *testing.T) {
	valid := SMTPConfig{Host: "mail.example", Port: 587, User: testUser, Password: testPass, FromEmail: "from@example.com", TLS: TLSStart, Auth: AuthPlain}
	tests := []struct {
		name   string
		change func(*SMTPConfig)
		want   error // nil: any other error
		ok     bool
	}{
		{"complete", func(*SMTPConfig) {}, nil, true},
		{"no sign-in", func(c *SMTPConfig) { c.Auth, c.User, c.Password = AuthNone, "", "" }, nil, true},
		{"auto without a user", func(c *SMTPConfig) { c.Auth, c.User, c.Password = AuthAuto, "", "" }, nil, true},
		{"auto without a password", func(c *SMTPConfig) { c.Auth, c.Password = AuthAuto, "" }, ErrIncomplete, false},
		{"no host", func(c *SMTPConfig) { c.Host = "" }, ErrIncomplete, false},
		{"no sender", func(c *SMTPConfig) { c.FromEmail = "" }, ErrIncomplete, false},
		{"no user", func(c *SMTPConfig) { c.User = "" }, ErrIncomplete, false},
		{"no password", func(c *SMTPConfig) { c.Password = "" }, ErrIncomplete, false},
		{"open password", func(c *SMTPConfig) { c.TLS = TLSNone }, ErrAuthInsecure, false},
		{"unknown encryption", func(c *SMTPConfig) { c.TLS = "ssl" }, nil, false},
		{"unknown sign-in", func(c *SMTPConfig) { c.Auth = "ntlm" }, nil, false},
		{"no port", func(c *SMTPConfig) { c.Port = 0 }, nil, false},
		{"port too big", func(c *SMTPConfig) { c.Port = 65536 }, nil, false},
		{"bad sender", func(c *SMTPConfig) { c.FromEmail = "nobody" }, nil, false},
		{"bad sender, no password", func(c *SMTPConfig) { c.FromEmail, c.Password = "nobody", "" }, nil, false},
		{"sender with a name", func(c *SMTPConfig) { c.FromEmail = "A <a@example.com>" }, nil, false},
	}
	for _, tt := range tests {
		config := valid
		tt.change(&config)
		err := config.Validate()
		if (err == nil) != tt.ok || tt.want != nil && !errors.Is(err, tt.want) || tt.want == nil && errors.Is(err, ErrIncomplete) {
			t.Errorf("%s: Validate() = %v, want %v, ok %t", tt.name, err, tt.want, tt.ok)
		}
	}
}

// Settings from before the choice of encryption and sign-in work as they did.
func TestSMTPFromSettings_Defaults(t *testing.T) {
	got := SMTPFromSettings(map[string]any{"smtp_host": "mail.example", "smtp_port": "587", "smtp_user": "u", "smtp_pass": "p", "from_email": "a@example.com", "from_name": "A"})
	want := SMTPConfig{Host: "mail.example", Port: 587, User: "u", Password: "p", FromEmail: "a@example.com", FromName: "A", TLS: TLSStart, Auth: AuthPlain}
	if got != want {
		t.Errorf("SMTPFromSettings() = %+v, want %+v", got, want)
	}
}
