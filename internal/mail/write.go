package mail

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"html/template"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/utils"
)

// permanent is a fault in the request to send an email.
func permanent(err error) *Error {
	return &Error{Stage: StageTemplate, Answer: err.Error(), Permanent: true, err: err}
}

// write makes the subject and the body of an email.
func write(ctx context.Context, name, locale string, vars Vars) (subject, html string, err error) {
	if name == nameBase || !slices.Contains(Names, name) {
		return "", "", permanent(fmt.Errorf("there is no email %q", name))
	}
	values, err := valuesFor(name, vars.Data)
	if err != nil {
		return "", "", permanent(err)
	}

	if Editable(name) {
		return writeOwn(ctx, name, locale, vars.OrgID, values)
	}
	values["Branding"] = brandValues(nil)
	locale = cmp.Or(Locale(locale), "en")
	return finish(BuiltIn(nameBase, locale).Content, BuiltIn(name, locale), values)
}

// finish renders texts that have no replacement.
func finish(frame string, text Template, values map[string]any) (subject, html string, err error) {
	if subject, html, err = render(frame, text, values); err != nil {
		return "", "", permanent(err)
	}
	return subject, html, nil
}

// needsLink tells whether the email is useless without the link to the document.
func needsLink(name string) bool { return name == "invitation" || name == "reminder" }

// renderOwn renders an email with a text or a frame of an organization. An email that needs the
// link to the document must show it.
func renderOwn(name, frame string, text Template, values map[string]any) (subject, body string, err error) {
	if subject, body, err = render(frame, text, values); err != nil || !needsLink(name) {
		return subject, body, err
	}
	// In a tag the link is not always the same as in a text: "ü" becomes "%c3%bc" there.
	_, tag, err := render(insertContent, Template{Content: `{{define "content"}}<a href="{{.SigningLink}}">{{end}}`}, values)
	if err != nil {
		return "", "", err
	}
	link, _ := values["SigningLink"].(string)
	address := html.UnescapeString(strings.TrimSuffix(strings.TrimPrefix(tag, `<a href="`), `">`))
	if shown := html.UnescapeString(body); !strings.Contains(shown, link) && !strings.Contains(shown, address) {
		return "", "", &TemplateError{Reason: "{{.SigningLink}} is missing, without it nobody can open the document"}
	}
	return subject, body, nil
}

// valuesFor gives every variable of the email a text. A name that the email does not know is a
// mistake in the code that sends it.
func valuesFor(name string, data map[string]any) (map[string]any, error) {
	values := map[string]any{}
	for _, variable := range variables(name) {
		values[variable] = ""
	}
	for key, value := range data {
		text, ok := value.(string)
		if _, known := values[key]; !known || !ok {
			return nil, fmt.Errorf("the email %s has no text %s", name, key)
		}
		values[key] = text
	}
	return values, nil
}

func brandValues(brand map[string]any) map[string]any {
	text := func(key, fallback string) string {
		return cmp.Or(utils.GetStringFromMap(brand, key, ""), fallback)
	}
	logo, css := text("logo_url", ""), text("custom_css", "")
	// The page of the brand stores an uploaded logo as a data URL, which mail programs do not show.
	if !strings.HasPrefix(logo, "https://") && !strings.HasPrefix(logo, "http://") {
		logo = ""
	}
	// CSS goes into the email as it is, so it must not be able to end the <style>.
	if strings.Contains(css, "<") {
		css = ""
	}
	return map[string]any{
		"CompanyName":     text("company_name", "goSign"),
		"PrimaryColor":    text("primary_color", "#4F46E5"),
		"LogoURL":         logo,
		"CustomCSS":       template.CSS(css),
		"EmailFooterText": text("email_footer_text", ""),
		"TermsURL":        text("terms_url", ""),
		"PrivacyURL":      text("privacy_url", ""),
	}
}

// sender is the organization of an email and what it has written itself.
type sender struct {
	org       *models.Organization
	brand     map[string]any
	templates []models.EmailTemplate
}

func readSender(ctx context.Context, orgID, name string) (s sender, err error) {
	if orgID == "" {
		return s, permanent(fmt.Errorf("the email %s needs an organization", name))
	}
	s.org, err = queries.DB.GetSender(ctx, orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, permanent(errors.New("the organization does not exist"))
	}
	if err != nil {
		return s, fmt.Errorf("mail: read the organization: %w", err)
	}
	if s.brand, err = queries.DB.GetBrand(ctx, orgID); err != nil {
		return s, fmt.Errorf("mail: %w", err)
	}
	if s.templates, err = queries.DB.GetEmailTemplates(ctx, orgID, []string{nameBase, name}, Locales); err != nil {
		return s, fmt.Errorf("mail: %w", err)
	}
	return s, nil
}

// template returns what the organization has written for the email in the language.
func (s sender) template(name, language string) (Template, bool) {
	i := slices.IndexFunc(s.templates, func(t models.EmailTemplate) bool { return t.Name == name && t.Locale == language })
	if i < 0 {
		return Template{}, false
	}
	return Template{s.templates[i].Subject, s.templates[i].Content}, true
}

// works tells whether a template of the organization could be used, and logs why not.
func (s sender) works(name, language string, err error) bool {
	if err != nil {
		logging.Log.Warn().Err(err).Str("organization_id", s.org.ID).Str("template", name).Str("locale", language).
			Msg("The email template of the organization does not work, the built-in one is used")
	}
	return err == nil
}

// writeOwn writes an email that the organization may have replaced. It looks for the text of the
// organization in the language of the recipient, the file in this language, the text of the
// organization in its own language, the English file. The frame has the language of the text. A
// text of the organization that does not work is skipped: the email is more important.
func writeOwn(ctx context.Context, name, locale, orgID string, values map[string]any) (subject, html string, err error) {
	from, err := readSender(ctx, orgID, name)
	if err != nil {
		return "", "", err
	}
	values["Branding"] = brandValues(from.brand)
	if values["SenderName"] == "" {
		values["SenderName"] = from.org.Name
	}

	language := Locale(cmp.Or(locale, from.org.Locale))
	ifMissing := language
	if language == "" {
		language, ifMissing = Locale(from.org.Locale), "en"
	}
	text, own := from.template(name, language)
	if own {
		text.Subject = cmp.Or(text.Subject, BuiltIn(name, language).Subject)
		_, _, err := renderOwn(name, BuiltIn(nameBase, language).Content, text, values)
		own = from.works(name, language, err)
	}
	if !own {
		language = ifMissing
		text = BuiltIn(name, language)
	}
	if frame, ok := from.template(nameBase, language); ok {
		subject, html, err := renderOwn(name, frame.Content, text, values)
		if from.works(nameBase, language, err) {
			return subject, html, nil
		}
	}
	return finish(BuiltIn(nameBase, language).Content, text, values)
}
