//go:debug x509usefallbackroots=1

package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

const (
	emailSettings = "/v1/server/settings/email"
	emailTest     = emailSettings + "/test"
)

// smtpForm is the body that the page sends.
type smtpForm struct {
	Host string `json:"smtp_host"`
	Port string `json:"smtp_port"`
	TLS  string `json:"smtp_tls"`
	Auth string `json:"smtp_auth"`
	User string `json:"smtp_user"`
	Pass string `json:"smtp_pass"`
	From string `json:"from_email"`
	Name string `json:"from_name"`
	To   string `json:"to_email,omitempty"`
}

func formFor(s *testutil.SMTPServer) smtpForm {
	return smtpForm{
		Host: "127.0.0.1", Port: fmt.Sprint(s.Port), TLS: s.TLS, Auth: mail.AuthPlain,
		User: s.User, Pass: s.Pass, From: "from@example.com", Name: "goSign",
	}
}

func (f smtpForm) json(t *testing.T) string {
	t.Helper()

	body, err := json.Marshal(f)
	if err != nil {
		t.Fatalf("encode form: %v", err)
	}
	return string(body)
}

func startTLSServer(t *testing.T) *testutil.SMTPServer {
	return testutil.StartSMTP(t, &testutil.SMTPServer{TLS: mail.TLSStart, Auth: "PLAIN", User: "robot", Pass: "hidden-smtp"})
}

func (a accessApp) emailData(t *testing.T) map[string]any {
	t.Helper()

	all, err := queries.NewSettingQueries(a.pool).GetAllGlobalSettings(t.Context())
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	return all["smtp"]
}

func TestSMTPSettings_SaveAndShow(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	assertShown := func(step, tls, auth string, passwordSet bool) {
		t.Helper()
		got := app.send(t, admin, http.MethodGet, "/v1/server/settings", "")
		want := []string{`"smtp_tls":"` + tls + `"`, `"smtp_auth":"` + auth + `"`, fmt.Sprintf(`"smtp_pass_set":%t`, passwordSet)}
		for _, part := range want {
			if !strings.Contains(got.body, part) {
				t.Errorf("%s: %s, want %s", step, got.body, part)
			}
		}
	}

	assertShown("older settings", "starttls", "plain", false)

	server := startTLSServer(t)
	form := formFor(server)
	form.Auth = mail.AuthAuto
	app.assert(t, admin, http.MethodPut, emailSettings, form.json(t), http.StatusOK, "")
	form.Pass = ""
	app.assert(t, admin, http.MethodPut, emailSettings, form.json(t), http.StatusOK, "")
	assertShown("an empty password", "starttls", "auto", true)

	// The mails of the app go the way that was saved, at once and after a restart.
	restarted := initNotificationService(queries.NewSettingQueries(app.pool))
	for i, service := range []interface {
		Send(*models.Notification) error
	}{app.notifications, restarted} {
		if err := service.Send(&models.Notification{Type: models.NotificationTypeEmail, Recipient: "to@example.com", Subject: "Hi", Body: "text"}); err != nil {
			t.Errorf("service %d: %v", i, err)
		}
	}
	if mails := server.Mails(); len(mails) != 2 || mails[0].Login != "PLAIN" || !mails[1].Encrypted {
		t.Errorf("mails = %+v, want two with a sign-in and TLS", mails)
	}

	form.Auth = mail.AuthNone
	app.assert(t, admin, http.MethodPut, emailSettings, form.json(t), http.StatusOK, "")
	assertShown("no sign-in", "starttls", "none", false)

	app.exec(t, `DELETE FROM setting WHERE key = 'smtp'`)
	assertShown("nothing is stored", "starttls", "plain", false)
}

func TestSMTPSettings_Refused(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	server := startTLSServer(t)

	before := app.settingsData(t)
	for name, change := range map[string]func(*smtpForm){
		"encryption":           func(f *smtpForm) { f.TLS = "ssl" },
		"sign-in":              func(f *smtpForm) { f.Auth = "ntlm" },
		"port":                 func(f *smtpForm) { f.Port = "smtp" },
		"line break in name":   func(f *smtpForm) { f.Name = "x\r\nBcc: victim@example.com" },
		"line break in sender": func(f *smtpForm) { f.From = "a@example.com\nb" },
	} {
		form := formFor(server)
		change(&form)
		for method, path := range map[string]string{http.MethodPut: emailSettings, http.MethodPost: emailTest} {
			if got := app.send(t, admin, method, path, form.json(t)); got.status != http.StatusBadRequest || got.Code != "validation_failed" {
				t.Errorf("%s: %s: %d %s, want 400", name, method, got.status, got.body)
			}
		}
	}
	if app.settingsData(t) != before || len(server.Commands()) != 0 {
		t.Errorf("a refused request changed the settings or reached the server: %v", server.Commands())
	}
}

// Without encryption no password leaves the server, neither a new one nor the saved one.
func TestSMTP_NoneWithPassword(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	server := startTLSServer(t)
	form := formFor(server)
	app.assert(t, admin, http.MethodPut, emailSettings, form.json(t), http.StatusOK, "")

	before := app.settingsData(t)
	form.TLS = mail.TLSNone
	for auth, password := range map[string]string{mail.AuthAuto: "hidden-new", mail.AuthPlain: "", mail.AuthLogin: ""} {
		form.Pass, form.Auth = password, auth
		app.assert(t, admin, http.MethodPut, emailSettings, form.json(t), http.StatusBadRequest, "smtp_auth_insecure")
		app.assert(t, admin, http.MethodPost, emailTest, form.json(t), http.StatusBadRequest, "smtp_auth_insecure")
	}
	if app.settingsData(t) != before || len(server.Commands()) != 0 {
		t.Errorf("a refused request changed the settings or reached the server: %v", server.Commands())
	}

	form.Auth = mail.AuthNone
	app.assert(t, admin, http.MethodPut, emailSettings, form.json(t), http.StatusOK, "")
	if password := app.emailData(t)["smtp_pass"]; password != "" {
		t.Error("the choice of no sign-in keeps the password")
	}
}

// The saved password does not follow the settings to another server.
func TestSMTPSettings_OtherServerNeedsPassword(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	form := formFor(startTLSServer(t))
	form.Host = "mail.example"
	app.assert(t, admin, http.MethodPut, emailSettings, form.json(t), http.StatusOK, "")
	assertRefused := func(name, body string) {
		t.Helper()
		before := app.settingsData(t)
		if got := app.send(t, admin, http.MethodPut, emailSettings, body); got.status != http.StatusBadRequest || got.Code != "smtp_password_required" {
			t.Errorf("%s: %d %s, want 400 smtp_password_required", name, got.status, got.body)
		}
		if app.settingsData(t) != before {
			t.Errorf("%s: a refused request changed the settings", name)
		}
	}

	otherHost, otherPort := form, form
	otherHost.Pass, otherHost.Host = "", "evil.example"
	otherPort.Pass, otherPort.Port = "", "2525"
	assertRefused("other host", otherHost.json(t))
	assertRefused("other port", otherPort.json(t))
	assertRefused("old names of the fields", `{"host":"evil.example","port":2525}`)

	// It shows as empty, but it is there again as soon as the server gets the right key.
	app.exec(t, `UPDATE setting SET value = value || '{"smtp_pass":"enc:v1:unreadable"}' WHERE key = 'smtp'`)
	assertRefused("password that cannot be read", otherHost.json(t))

	otherHost.Pass = "hidden-new"
	app.assert(t, admin, http.MethodPut, emailSettings, otherHost.json(t), http.StatusOK, "")
	if saved := app.emailData(t); saved["smtp_host"] != "evil.example" || saved["smtp_pass"] != "hidden-new" {
		t.Error("the new server is not saved with its password")
	}
}

func TestSMTPSettings_NoPasswordNeeded(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	form := formFor(startTLSServer(t))
	form.Host = "mail.example"
	app.assert(t, admin, http.MethodPut, emailSettings, form.json(t), http.StatusOK, "")

	form.Pass, form.Host, form.TLS = "", "MAIL.example", mail.TLSImplicit
	app.assert(t, admin, http.MethodPut, emailSettings, form.json(t), http.StatusOK, "")
	if app.emailData(t)["smtp_pass"] != "hidden-smtp" {
		t.Error("the same server lost its password")
	}
	form.Host, form.Auth = "other.example", mail.AuthNone
	app.assert(t, admin, http.MethodPut, emailSettings, form.json(t), http.StatusOK, "")
	form.Host, form.Auth = "third.example", mail.AuthPlain // nothing is saved any more
	app.assert(t, admin, http.MethodPut, emailSettings, form.json(t), http.StatusOK, "")
}

// Another address in the form could be the server of somebody who wants the saved password.
func TestSMTPTest_SavedPasswordOnlySameHost(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	server, other := startTLSServer(t), startTLSServer(t)
	form := formFor(server)
	form.Host = "localhost"
	app.assert(t, admin, http.MethodPut, emailSettings, form.json(t), http.StatusOK, "")

	form.Pass = ""
	for name, change := range map[string]func(*smtpForm){
		"other host": func(f *smtpForm) { f.Host = "127.0.0.1" },
		"other port": func(f *smtpForm) { f.Port = fmt.Sprint(other.Port) },
	} {
		changed := form
		change(&changed)
		if got := app.send(t, admin, http.MethodPost, emailTest, changed.json(t)); got.status != http.StatusBadRequest || got.Code != "validation_failed" {
			t.Errorf("%s: %d %s, want 400 for the missing password", name, got.status, got.body)
		}
	}
	if len(server.Commands()) != 0 || len(other.Commands()) != 0 {
		t.Errorf("the servers got %v and %v, want no connection", server.Commands(), other.Commands())
	}

	form.Host = "LocalHost"
	app.assert(t, admin, http.MethodPost, emailTest, form.json(t), http.StatusOK, "")
	form.To = "to@example.com"
	app.assert(t, admin, http.MethodPost, emailTest, form.json(t), http.StatusOK, "")
	mails := server.Mails()
	if len(mails) != 2 || mails[0].Login != "PLAIN" || mails[0].To != testutil.AdminUser.Email || mails[1].To != "to@example.com" {
		t.Errorf("mails = %+v, want one to the administrator and one to the address", mails)
	}

	// A saved password that cannot be read is a missing one.
	app.exec(t, `UPDATE setting SET value = value || '{"smtp_pass":"old-plain-text"}' WHERE key = 'smtp'`)
	app.assert(t, admin, http.MethodPost, emailTest, form.json(t), http.StatusBadRequest, "validation_failed")
}

func TestSMTPTest_Failure(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	server := testutil.StartSMTP(t, &testutil.SMTPServer{
		TLS: mail.TLSStart, Auth: "PLAIN", User: "robot", Pass: "hidden-smtp",
		Replies: map[string]string{"AUTH": "535 5.7.8 hidden-smtp is wrong in {auth}"},
	})

	got := app.send(t, admin, http.MethodPost, emailTest, formFor(server).json(t))
	var data map[string]string
	if err := json.Unmarshal(got.Data, &data); err != nil || got.status != http.StatusBadGateway || got.Code != "smtp_failed" {
		t.Fatalf("%d %s, want 502 smtp_failed", got.status, got.body)
	}
	if data["stage"] != "login" || data["error"] != "535 5.7.8 *** is wrong in ***" {
		t.Errorf("data = %v, want the stage and the answer without the password", data)
	}
	if slices.Contains(server.Commands(), "MAIL") {
		t.Error("the message was sent without a sign-in")
	}
}
