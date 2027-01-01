package detect_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/pkg/pdf/detect"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/text"
)

// lines are lines of a page with the texts, whose characters stand side by side, a hundredth of the page each.
// A character after '~' is one that PDFium has generated.
func lines(texts ...string) []text.Line {
	var chars []engine.Char
	for row, s := range texts {
		generated, column := false, 0
		for _, r := range s {
			if r == '~' {
				generated = true
				continue
			}
			c := engine.Char{Rune: r, Generated: generated}
			if !generated {
				c.Box = engine.Box{X: float64(column) / 100, Y: float64(row) / 10, W: 0.01, H: 0.02}
			}
			chars, generated = append(chars, c), false
			column++
		}
		chars = append(chars, engine.Char{Rune: '\r', Generated: true}, engine.Char{Rune: '\n', Generated: true})
	}
	return text.Lines(0, chars)
}

// read is the tags without their places, and the codes of the problems.
func read(texts ...string) (tags []detect.Tag, codes []string) {
	tags, problems := detect.Tags(lines(texts...))
	for i := range tags {
		tags[i].From, tags[i].To, tags[i].Area, tags[i].Text = 0, 0, engine.Box{}, ""
	}
	for _, p := range problems {
		codes = append(codes, p.Code)
	}
	return tags, codes
}

func TestTags_Grammar(t *testing.T) {
	long := strings.Repeat("a", 101)
	for source, want := range map[string]detect.Tag{
		"{{signature}}":                                   {Type: "signature"},
		"{{ Signature  Signer = Client }}":                {Type: "signature", Signer: "Client"},
		`{{text name="ИНН" signer=2 width=160 optional}}`: {Type: "text", Name: "ИНН", Signer: "2", Width: 160, Optional: true},
		"{{TEXT NAME=a HEIGHT=20.5 OPTIONAL}}":            {Type: "text", Name: "a", Height: 20.5, Optional: true},
		`{{select options="Yes; No ;Yes;"}}`:              {Type: "select", Options: []string{"Yes", "No"}},
		`{{multiple options="1,5 kg;2 kg"}}`:              {Type: "multiple", Options: []string{"1,5 kg", "2 kg"}},
		"{{radio name=size options=S}}":                   {Type: "radio", Name: "size", Options: []string{"S"}},
		`{{date format="MMMM D, YYYY"}}`:                  {Type: "date", Format: "MMMM D, YYYY"},
		"{{number format=USD}}":                           {Type: "number", Format: "usd"},
		`{{text name=""}}`:                                {},
		"{{}}":                                            {},
		"{{cells}}":                                       {},
		"{{client_name}}":                                 {},
		"{{=x}}":                                          {},
		"{{text size=2}}":                                 {},
		"{{text required}}":                               {},
		"{{text options=a}}":                              {},
		"{{text format=usd}}":                             {},
		"{{text name=a name=b}}":                          {},
		`{{text name="a}}`:                                {},
		"{{text name=" + long + "}}":                      {},
		"{{text signer=0}}":                               {},
		"{{text width=0}}":                                {},
		"{{text width=NaN}}":                              {},
		"{{text height=1e9}}":                             {},
		"{{select}}":                                      {},
		"{{radio options=a;b}}":                           {},
		"{{number format=x}}":                             {},
		"{{date format=tomorrow}}":                        {},
		"{{text":                                          {},
		"{{text name=" + strings.Repeat("a ", 300) + "}}": {},
	} {
		tags, codes := read("Before " + source + " after")
		if want.Type == "" {
			if len(tags) != 0 || len(codes) != 1 {
				t.Errorf("%q: tags %+v, problems %v, want one problem", source, tags, codes)
			}
			continue
		}
		if len(codes) != 0 || len(tags) != 1 || !reflect.DeepEqual(tags[0], want) {
			t.Errorf("%q: tags %+v, problems %v, want %+v", source, tags, codes, want)
		}
	}
}

func TestTags_Places(t *testing.T) {
	tags, problems := detect.Tags(lines("a {{date}} b {{phone}}", "{{image}}"))
	if len(problems) != 0 || len(tags) != 3 {
		t.Fatalf("tags %+v, problems %+v", tags, problems)
	}
	first := tags[0]
	if first.Text != "{{date}}" || first.From != 2 || first.To != 10 || first.Page != 0 {
		t.Errorf("tag = %+v", first)
	}
	if b := first.Area; b.X != 0.02 || b.Y != 0 || b.W < 0.0799 || b.W > 0.0801 || b.H != 0.02 {
		t.Errorf("area = %+v", b)
	}
	// The line break takes two characters of the page.
	if tags[2].From != 24 || tags[2].Area.Y != 0.1 {
		t.Errorf("tag of the second line = %+v", tags[2])
	}
}

// Editors put their own quotation marks in the place of the typed ones.
func TestTags_WordQuotes(t *testing.T) {
	for _, source := range []string{
		`{{text name=“Full name” signer=«Client»}}`,
		`{{text name=„Full name“ signer=‘Client’}}`,
		`{{text name=”Full name” signer=‚Client‘}}`,
		`{{text name=″Full name″ signer='Client'}}`,
		"{{text name=\"Full\u00a0name\" signer=Client}}",
	} {
		tags, codes := read(source)
		if len(codes) != 0 || len(tags) != 1 || tags[0].Signer != "Client" || strings.Replace(tags[0].Name, "\u00a0", " ", 1) != "Full name" {
			t.Errorf("%q: tags %+v, problems %v", source, tags, codes)
		}
	}
}

// A tag that a line break splits is told with its text.
func TestTags_SplitRuns(t *testing.T) {
	_, problems := detect.Tags(lines("Sign here: {{signature", "signer=2}}", "{{text {{date}}"))
	var got []string
	for _, p := range problems {
		got = append(got, p.Code+" "+p.Text)
	}
	want := []string{"broken_tag {{signature", "broken_tag {{text"}
	if !slices.Equal(got, want) {
		t.Errorf("problems = %q, want %q", got, want)
	}

	// Spaces that PDFium puts between letters that stand apart, and characters that nobody sees.
	for _, source := range []string{"{~ {~ d~ ate}}", "{{da\u00adte}}", "{{date\u200b name=a}}", "{{signature~ signer=a}}"} {
		if tags, codes := read(source); len(tags) != 1 || len(codes) != 0 {
			t.Errorf("%q: tags %+v, problems %v", source, tags, codes)
		}
	}
}

func FuzzTags(f *testing.F) {
	for _, seed := range []string{
		"{{signature}}", `{{text name="a" signer=2 width=1 optional}}`, "{{{{}}}}", "{ {~ }}", "{{radio options=a;b}}\n{{", "{{x=\"", "}}{{",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, source string) {
		page := lines(strings.Split(source, "\n")...)
		count := 0
		for _, line := range page {
			count = line.First + len(line.Chars)
		}
		tags, problems := detect.Tags(page)
		end := 0
		for _, tag := range tags {
			if tag.From < end || tag.To <= tag.From || tag.To > count || tag.Type == "" {
				t.Fatalf("tag %+v after %d, of %d characters", tag, end, count)
			}
			end = tag.To
		}
		for _, p := range problems {
			if p.Code == "" || len([]rune(p.Text)) > 200 {
				t.Fatalf("problem %+v", p)
			}
		}
	})
}

// With letters that stand apart PDFium gives one space of its own for the spacing around a space of the file,
// which is lost: only the wider gap shows it. Measured on the files of Writer and Chrome. Quartz keeps the space,
// and sets a pair of letters such as "fi" closer than the others.
func TestTags_SpacedLetters(t *testing.T) {
	var chars []engine.Char
	x := 0.0
	for i, r := range `{{file name="a b" optional}}` {
		const width, spacing = 0.01, 0.004
		if r == ' ' {
			x += width + spacing // the space and its spacing
			continue
		}
		if i > 0 {
			chars = append(chars, engine.Char{Rune: ' ', Generated: true})
		}
		chars = append(chars, engine.Char{Rune: r, Box: engine.Box{X: x, Y: 0.1, W: width, H: 0.02}})
		x += width + spacing
		if r == 'f' {
			x -= 0.8 * spacing
		}
	}

	tags, problems := detect.Tags(text.Lines(0, chars))
	if len(problems) != 0 || len(tags) != 1 {
		t.Fatalf("tags %+v, problems %+v", tags, problems)
	}
	if got := tags[0]; got.Type != "file" || got.Name != "a b" || !got.Optional {
		t.Errorf("tag = %+v", got)
	}
}

// A tag in slanted or upright text has no box that a field or a white rectangle could take.
func TestTags_Tilted(t *testing.T) {
	line := lines("{{date}}")
	for i := range line[0].Chars {
		line[0].Chars[i].Box.Y += 0.01 * float64(i)
	}
	tags, problems := detect.Tags(line)
	if len(tags) != 0 || len(problems) != 1 || problems[0].Code != "tilted_tag" {
		t.Errorf("tags %+v, problems %+v, want tilted_tag", tags, problems)
	}
}

// A line of nothing but opening braces takes time in proportion to its length.
func TestTags_ManyOpenings(t *testing.T) {
	line := lines(strings.Repeat("{", 400_000))
	start := time.Now()
	if tags, _ := detect.Tags(line); len(tags) != 0 {
		t.Errorf("%d tags", len(tags))
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the line took %s", took)
	}
}
