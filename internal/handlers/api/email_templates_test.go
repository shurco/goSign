package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

const emailTemplates = "/settings/email/templates"

// emailTemplateAnswer is what the routes answer.
type emailTemplateAnswer struct {
	status  int
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Template  models.EmailTemplate   `json:"template"`
		Templates []models.EmailTemplate `json:"templates"`
	} `json:"data"`
}

func TestEmailTemplates_ReplaceAndRestore(t *testing.T) {
	app := settingsApp(testutil.User1)
	NewEmailTemplateHandler(&queries.EmailTemplateQueries{Pool: testutil.NewTestDB(t)}).RegisterRoutes(app.Group(emailTemplates))
	send := func(method, path, body string) emailTemplateAnswer {
		t.Helper()
		req := httptest.NewRequest(method, emailTemplates+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req, testutil.WaitForHandler)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		got := emailTemplateAnswer{status: resp.StatusCode}
		if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
			t.Fatalf("%s %s: decode: %v", method, path, err)
		}
		return got
	}
	assertTemplate := func(step string, got models.EmailTemplate, custom bool, subject, content string) {
		t.Helper()
		if got.Name != "invitation" || got.Locale != "ru" || got.Subject != subject || got.Content != content ||
			got.Custom != custom || !got.Editable || (got.UpdatedAt != nil) != custom {
			t.Errorf("%s: %+v, want custom = %t with the subject %q", step, got, custom, subject)
		}
	}
	const path = "/invitation?locale=ru"
	builtIn := mail.BuiltIn("invitation", "ru")

	all := send(http.MethodGet, "", "").Data.Templates
	seen, editable := map[string]bool{}, 0
	for _, template := range all {
		seen[template.Name+template.Locale] = true
		if template.Custom || template.Content == "" {
			t.Errorf("list: %s/%s: custom = %t with %q", template.Name, template.Locale, template.Custom, template.Content)
		}
		if template.Editable {
			editable++
		}
	}
	if len(seen) != 19*7 || len(all) != 19*7 || editable != 6*7 {
		t.Errorf("list: %d emails, %d different, %d editable, want 133, 133, 42", len(all), len(seen), editable)
	}
	assertTemplate("before", send(http.MethodGet, path, "").Data.Template, false, builtIn.Subject, builtIn.Content)

	const content = `{{define "content"}}Привет, {{.RecipientName}}: {{.SigningLink}}{{end}}`
	body, err := json.Marshal(models.EmailTemplateRequest{Subject: "Подпишите", Content: content})
	if err != nil {
		t.Fatal(err)
	}
	assertTemplate("saved", send(http.MethodPut, "/invitation?locale=ru-RU", string(body)).Data.Template, true, "Подпишите", content)
	assertTemplate("read", send(http.MethodGet, path, "").Data.Template, true, "Подпишите", content)
	custom := 0
	for _, template := range send(http.MethodGet, "", "").Data.Templates {
		if template.Custom {
			custom++
			assertTemplate("list", template, true, "Подпишите", content)
		}
	}
	if custom != 1 {
		t.Errorf("list: %d custom emails, want 1", custom)
	}

	for step, tt := range map[string]struct {
		method, path, body string
		status             int
		code, message      string
	}{
		"invalid":         {http.MethodPut, path, `{"content":"{{define \"content\"}}\n{{.Password}}{{end}}"}`, http.StatusBadRequest, "email_template_invalid", "line 2: {{.Password}}"},
		"no link":         {http.MethodPut, path, `{"content":"{{define \"content\"}}{{end}}"}`, http.StatusBadRequest, "email_template_invalid", "{{.SigningLink}} is missing"},
		"empty":           {http.MethodPut, path, `{}`, http.StatusBadRequest, "email_template_invalid", "{{define"},
		"not JSON":        {http.MethodPut, path, `{`, http.StatusBadRequest, "validation_failed", ""},
		"unknown":         {http.MethodPut, "/letter?locale=ru", string(body), http.StatusNotFound, "not_found", ""},
		"no language":     {http.MethodPut, "/invitation", string(body), http.StatusBadRequest, "validation_failed", "locale must be one of de, en"},
		"other language":  {http.MethodGet, "/invitation?locale=zh", "", http.StatusBadRequest, "validation_failed", "locale"},
		"sign-in":         {http.MethodPut, "/password_reset?locale=ru", string(body), http.StatusConflict, "email_template_protected", ""},
		"restore sign-in": {http.MethodDelete, "/org_invite?locale=ru", "", http.StatusConflict, "email_template_protected", ""},
	} {
		if got := send(tt.method, tt.path, tt.body); got.status != tt.status || got.Code != tt.code || !strings.Contains(got.Message, tt.message) {
			t.Errorf("%s: %+v, want %d %s %q", step, got, tt.status, tt.code, tt.message)
		}
	}
	assertTemplate("after the refusals", send(http.MethodGet, path, "").Data.Template, true, "Подпишите", content)

	for _, step := range []string{"restored", "restored again"} {
		assertTemplate(step, send(http.MethodDelete, path, "").Data.Template, false, builtIn.Subject, builtIn.Content)
	}
	if got := send(http.MethodGet, "/verify_email?locale=ru", ""); got.status != http.StatusOK || got.Data.Template.Editable {
		t.Errorf("sign-in email: %+v, want it readable and not editable", got)
	}
}

// The cause of a failure stays in the log.
func TestEmailTemplates_DatabaseFailure(t *testing.T) {
	pool := testutil.NewTestDB(t)
	pool.Close()
	app := settingsApp(testutil.User1)
	NewEmailTemplateHandler(&queries.EmailTemplateQueries{Pool: pool}).RegisterRoutes(app.Group(emailTemplates))

	for _, path := range []string{emailTemplates, emailTemplates + "/invitation?locale=en"} {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil), testutil.WaitForHandler)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if resp.StatusCode != http.StatusInternalServerError || strings.Contains(string(body), "pool") {
			t.Errorf("GET %s: %d %s, want 500 without the cause", path, resp.StatusCode, body)
		}
	}
}
