package mail

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"html/template"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/brand"
	filestore "github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/logging"
)

// permanent is a fault in the request to send an email.
func permanent(err error) *Error {
	return &Error{Stage: StageTemplate, Answer: err.Error(), Permanent: true, err: err}
}

// write makes an email: its subject, body, logo and reply address, and the name that it comes
// from, which is empty for an email that no organization sends.
func write(ctx context.Context, name, locale string, vars Vars) (m Message, from string, err error) {
	if name == nameBase || !slices.Contains(Names, name) {
		return m, "", permanent(fmt.Errorf("there is no email %q", name))
	}
	values, err := valuesFor(name, vars.Data)
	if err != nil {
		return m, "", permanent(err)
	}

	if !Editable(name) {
		values["Branding"] = brandValues(brand.Brand{}, nil)
		locale = cmp.Or(Locale(locale), "en")
		m.Subject, m.HTML, err = finish(BuiltIn(nameBase, locale).Content, BuiltIn(name, locale), values)
		return m, "", err
	}
	sender, err := readSender(ctx, vars.OrgID, name)
	if err != nil {
		return m, "", err
	}
	logo := sender.logo(ctx, vars.Files)
	values["Branding"] = brandValues(sender.brand, logo)
	if values["SenderName"] == "" {
		values["SenderName"] = sender.org.Name
	}
	m.Subject, m.HTML, err = writeOwn(sender, name, locale, values)
	// A frame of the organization may leave the logo out. A picture that nothing shows would be an
	// attachment.
	if logo != nil && strings.Contains(m.HTML, "cid:"+logoID) {
		m.Logo = logo
	}
	m.ReplyTo = cmp.Or(sender.brand.ReplyTo, vars.ReplyTo)
	return m, cmp.Or(sender.brand.SenderName, sender.brand.Name), err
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

// The largest logo in an email, in CSS pixels.
const logoWidth, logoHeight = 300, 60

// brandValues gives the frame of an email the brand of the organization. An email without one looks like Firmisto.
func brandValues(b brand.Brand, logo *brand.Picture) map[string]any {
	values := map[string]any{
		"CompanyName":     cmp.Or(b.Name, "Firmisto"),
		"PrimaryColor":    cmp.Or(b.Color, "#160a06"),
		"TextColor":       cmp.Or(b.TextColor, "#ffffff"),
		"LogoURL":         template.URL(""),
		"LogoWidth":       "",
		"EmailFooterText": b.Footer,
	}
	if logo != nil && logo.Width > 0 && logo.Height > 0 {
		// html/template knows no "cid:" and would take the address away.
		values["LogoURL"] = template.URL("cid:" + logoID)
		// Outlook takes the size from the tag, not from the style.
		scale := min(1, float64(logoWidth)/float64(logo.Width), float64(logoHeight)/float64(logo.Height))
		values["LogoWidth"] = strconv.Itoa(max(1, int(math.Round(scale*float64(logo.Width)))))
	}
	return values
}

// sender is the organization of an email and what it has written itself.
type sender struct {
	org       *models.Organization
	brand     brand.Brand
	templates []models.EmailTemplate
}

// logo reads the logo of the brand, nil if there is none to show. An email without the picture is
// better than no email.
func (s sender) logo(ctx context.Context, store *filestore.Store) *brand.Picture {
	if store == nil || s.brand.LogoFileID == "" {
		return nil
	}
	data, file, err := store.Open(ctx, s.org.ID, s.brand.LogoFileID)
	if err != nil {
		logging.Log.Warn().Err(err).Str("organization_id", s.org.ID).Msg("Failed to read the logo, the email goes without it")
		return nil
	}
	return &brand.Picture{Data: data, MIME: file.MIME, Width: int(file.Width), Height: int(file.Height)}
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
	if s.brand, err = brand.For(ctx, orgID); err != nil {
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
// text of the organization that does not work is skipped: the email is more important. The line
// "Signed via Firmisto" is not part of the frame: no organization can leave it out.
func writeOwn(from sender, name, locale string, values map[string]any) (subject, html string, err error) {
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
			return subject, signed(html, language), nil
		}
	}
	subject, html, err = finish(BuiltIn(nameBase, language).Content, text, values)
	return subject, signed(html, language), err
}

// signed puts the line of Firmisto at the end of the page.
func signed(page, language string) string {
	line := BuiltIn(nameSignature, language).Content
	if at := strings.LastIndex(page, "</body>"); at >= 0 {
		return page[:at] + line + "\n" + page[at:]
	}
	return page + line
}
