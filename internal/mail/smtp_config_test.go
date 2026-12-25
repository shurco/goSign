package mail

import (
	"errors"
	"testing"
)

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
