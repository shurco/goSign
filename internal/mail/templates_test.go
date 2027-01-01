package mail

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
)

func TestTemplates_AllLocales(t *testing.T) {
	if want := []string{"de", "en", "es", "fr", "it", "pt", "ru"}; !slices.Equal(Locales, want) || len(Names) != 13 {
		t.Fatalf("the languages %v and %d emails, want %v and 13", Locales, len(Names), want)
	}
	for _, name := range Names {
		for _, locale := range Locales {
			got := BuiltIn(name, locale)
			if name == nameBase {
				if !strings.Contains(got.Content, `<html lang="`+locale+`">`) {
					t.Errorf("%s/%s: another language in the frame", locale, name)
				}
				continue
			}
			for _, value := range []string{"", "https://example.com/sample"} {
				values := sampleValues(name, value)
				values["Branding"] = brandValues(queries.StoredBrand{BrandSettings: models.BrandSettings{Name: value, EmailFooter: value}})
				subject, html, err := render(BuiltIn(nameBase, locale).Content, got, values)
				if err != nil {
					t.Fatalf("%s/%s: %v", locale, name, err)
				}
				if subject == "" || !strings.Contains(html, "</html>") || strings.Contains(html, "ZgotmplZ") || strings.Contains(html, "{{") {
					t.Errorf("%s/%s: subject %q, body %s", locale, name, subject, html)
				}
			}
			if Editable(name) {
				if err := Check(name, got); err != nil {
					t.Errorf("%s/%s: Check() = %v", locale, name, err)
				}
			}
		}
	}
}

// A notice goes to a mailbox that the user may have lost, so it has no link and no variable of the change.
func TestTemplates_NoticesWithoutLink(t *testing.T) {
	for _, name := range notices {
		for _, locale := range Locales {
			if got := BuiltIn(name, locale); strings.Contains(got.Content, "href") || strings.Contains(got.Content, "{{.") {
				t.Errorf("%s/%s: %s, want only sentences", locale, name, got.Content)
			}
		}
	}
}

// insertion is a variable or a tag inside a text.
var insertion = regexp.MustCompile(`\{\{.*?\}\}|<.*?>`)

func TestTemplates_SameTexts(t *testing.T) {
	texts := func(locale string) map[string]string {
		t.Helper()
		file, err := files.ReadFile("templates/locales/" + locale + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var texts map[string]string
		if err := json.Unmarshal(file, &texts); err != nil {
			t.Fatal(err)
		}
		return texts
	}
	english := texts("en")
	for _, locale := range Locales {
		got := texts(locale)
		if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, slices.Sorted(maps.Keys(english))) {
			t.Errorf("%s: the keys %q differ from the English ones", locale, keys)
		}
		for key, text := range got {
			if want := insertion.FindAllString(english[key], -1); !slices.Equal(insertion.FindAllString(text, -1), want) {
				t.Errorf("%s: %s = %q, want %q in it", locale, key, text, want)
			}
			if locale != "en" && text == english[key] || strings.TrimSpace(text) == "" {
				t.Errorf("%s: %s is not translated", locale, key)
			}
		}
	}
}

// A mistake in the files stops the start of the program.
func TestAssemble_Mistakes(t *testing.T) {
	for name, tt := range map[string]struct{ markup, texts, want string }{
		"right":   {"Subject: [[a]]\n\n[[b]]{{.X}}", `{"a":"1","b":"2"}`, ""},
		"missing": {"[[a]][[b]]", `{"a":"1"}`, "en.json: no text b for templates/a.html"},
		"unused":  {"[[a]]", `{"a":"1","b":"2"}`, `en.json: no place for ["b"]`},
		"broken":  {"[[a]]", `{"a":1}`, "en.json"},
	} {
		got, err := assemble(fstest.MapFS{
			"templates/a.html":          {Data: []byte(tt.markup)},
			"templates/locales/en.json": {Data: []byte(tt.texts)},
		})
		if tt.want != "" {
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("%s: %v, want %q", name, err, tt.want)
			}
			continue
		}
		if want := (Template{"1", "2{{.X}}"}); err != nil || got["en"]["a"] != want {
			t.Errorf("%s: %v, %v, want %v", name, got, err, want)
		}
	}
}

// The emails that let people in have the same markup, and each one its own texts.
func TestAssemble_SharedMarkup(t *testing.T) {
	texts := func(without string) string {
		values := map[string]string{}
		for _, name := range signIn {
			if name != without {
				values[name+".note"] = "note of " + name
			}
		}
		file, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		return string(file)
	}
	assembleTexts := func(texts string) (map[string]map[string]Template, error) {
		return assemble(fstest.MapFS{
			"templates/sign_in.html":    {Data: []byte("[[.note]]")},
			"templates/locales/en.json": {Data: []byte(texts)},
		})
	}
	got, err := assembleTexts(texts(""))
	if err != nil || len(got["en"]) != 4 {
		t.Fatalf("%v, %v, want 4 emails", got, err)
	}
	for _, name := range signIn {
		if text := got["en"][name].Content; text != "note of "+name {
			t.Errorf("%s: %q", name, text)
		}
	}
	if _, err := assembleTexts(texts("org_invite")); err == nil || !strings.Contains(err.Error(), "no text org_invite.note for templates/sign_in.html") {
		t.Errorf("without a text: %v", err)
	}
}

func TestLocale(t *testing.T) {
	for tag, want := range map[string]string{
		"en": "en", "en-US": "en", "pt_BR": "pt", "RU": "ru", "": "", "zh": "", "eng": "", "../en": "",
	} {
		if got := Locale(tag); got != want {
			t.Errorf("Locale(%q) = %q, want %q", tag, got, want)
		}
	}
}
