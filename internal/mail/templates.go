package mail

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// nameBase is the frame around the text of every email, nameSignature the line below the emails of
// organizations.
const nameBase, nameSignature = "base", "signature"

// editable are the emails that an organization can write itself. The others are about signing
// in: with another text such an email could deceive its reader.
var editable = []string{nameBase, "invitation", "reminder", "completed", "declined", "expired"}

// signIn are the emails that let people in. They share the markup of sign_in.html, where a key
// like [[.intro]] stands for the text of the email, for example verify_email.intro.
var signIn = []string{"verify_email", "password_reset", "change_email", "org_invite"}

// notices tell about something that has happened, without a link. They share the markup of notice.html
// as the sign-in emails share theirs.
var notices = []string{"email_changed", "two_factor_on", "two_factor_off", "two_factor_wrong_codes",
	"recovery_code_used", "recovery_codes_replaced", "sign_in_linked"}

// alerts tell the people who look after an organization that something needs them. Each has its
// own markup with a link.
var alerts = []string{"webhook_disabled", "export_ready"}

// Names are all emails, and Locales the languages in which each of them exists.
var (
	Names   = slices.Concat(editable, signIn, notices, alerts)
	Locales = slices.Sorted(maps.Keys(builtIn))
)

// Template is the text of an email. The frame has no subject.
type Template struct {
	Subject string
	Content string
}

//go:embed templates
var files embed.FS

// builtIn has the emails that come with Firmisto by language and name. A mistake in the files stops
// the program at the start.
var builtIn = func() map[string]map[string]Template {
	templates, err := assemble(files)
	if err != nil {
		panic(err)
	}
	return templates
}()

// place is where the markup needs a text of the language, for example [[greeting]].
var place = regexp.MustCompile(`\[\[([\w.]+)]]`)

// assemble puts the texts of every language into the markup of every email. The variables of an
// email, like {{.RecipientName}}, stay in the result.
func assemble(files fs.FS) (map[string]map[string]Template, error) {
	languages, err := fs.Glob(files, "templates/locales/*.json")
	if err != nil {
		return nil, err
	}
	templates := map[string]map[string]Template{}
	for _, language := range languages {
		file, err := fs.ReadFile(files, language)
		if err != nil {
			return nil, err
		}
		var texts map[string]string
		if err := json.Unmarshal(file, &texts); err != nil {
			return nil, fmt.Errorf("%s: %w", language, err)
		}
		locale := strings.TrimSuffix(path.Base(language), ".json")
		if templates[locale], err = translate(files, locale, texts); err != nil {
			return nil, fmt.Errorf("%s: %w", language, err)
		}
	}
	return templates, nil
}

// translate makes the emails of one language. Every place needs a text, and every text a place.
func translate(files fs.FS, locale string, texts map[string]string) (map[string]Template, error) {
	markups, err := fs.Glob(files, "templates/*.html")
	if err != nil {
		return nil, err
	}
	unused := maps.Clone(texts)
	texts["locale"] = locale
	emails := map[string]Template{}
	for _, markup := range markups {
		file, err := fs.ReadFile(files, markup)
		if err != nil {
			return nil, err
		}
		names := []string{strings.TrimSuffix(path.Base(markup), ".html")}
		switch names[0] {
		case "sign_in":
			names = signIn
		case "notice":
			names = notices
		}
		for _, name := range names {
			source := place.ReplaceAllStringFunc(string(file), func(found string) string {
				key := strings.Trim(found, "[]")
				if strings.HasPrefix(key, ".") {
					key = name + key
				}
				text, ok := texts[key]
				if !ok {
					err = fmt.Errorf("no text %s for %s", key, markup)
				}
				delete(unused, key)
				return text
			})
			if err != nil {
				return nil, err
			}
			emails[name] = split(source)
		}
	}
	if len(unused) > 0 {
		return nil, fmt.Errorf("no place for %q", slices.Sorted(maps.Keys(unused)))
	}
	return emails, nil
}

// split takes the subject from the first line of an email. The frame has none.
func split(source string) Template {
	source = strings.TrimSuffix(source, "\n")
	if rest, ok := strings.CutPrefix(source, "Subject: "); ok {
		subject, content, _ := strings.Cut(rest, "\n\n")
		return Template{subject, content}
	}
	return Template{Content: source}
}

// BuiltIn returns the text that comes with Firmisto, for one of Names in one of Locales.
func BuiltIn(name, locale string) Template { return builtIn[locale][name] }

// Editable tells whether an organization can write the email itself.
func Editable(name string) bool { return slices.Contains(editable, name) }

// Locale returns the language of Locales for a tag like "en-US", empty if there is none.
func Locale(tag string) string {
	language, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(tag), "_", "-"), "-")
	if slices.Contains(Locales, language) {
		return language
	}
	return ""
}
