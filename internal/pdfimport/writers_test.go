package pdfimport

import (
	"context"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// importFile makes a template of a file of testdata, which must give no problem of a tag.
func (b bench) importFile(name string) (*queries.StoredTemplate, Report) {
	b.t.Helper()

	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		b.t.Fatal(err)
	}
	t := newTemplate()
	report, err := b.importer.Create(b.t.Context(), org, t, upload(data))
	if err != nil {
		b.t.Fatalf("%s: %v", name, err)
	}
	if len(report.Summary.Problems) > 0 {
		b.t.Errorf("%s: problems %+v", name, report.Summary.Problems)
	}
	return b.template(t.ID), report
}

// summary is a field as one line: its type, name, signer, options and number of places.
func summary(content docform.Form, f docform.Field) string {
	signer := slices.IndexFunc(content.Roles, func(r docform.Role) bool { return r.ID == f.RoleID }) + 1
	options := make([]string, len(f.Options))
	for i, o := range f.Options {
		options[i] = o.Label
	}
	return fmt.Sprintf("%s %q %d [%s] %d", f.Type, f.Name, signer, strings.Join(options, ";"), len(f.Places))
}

// tagsLeft is how many tags the text of the stored pages still has.
func (b bench) tagsLeft(content docform.Form) (left int) {
	b.t.Helper()

	for _, p := range content.Pages {
		data, _, err := b.importer.store.Open(b.t.Context(), org, p.FileID)
		if err != nil {
			b.t.Fatal(err)
		}
		err = testpdf.Engine(b.t).Do(context.Background(), data, func(d *engine.Doc) error {
			chars, _, err := d.Text(0)
			var s strings.Builder
			for _, c := range chars {
				s.WriteRune(c.Rune)
			}
			left += strings.Count(strings.ReplaceAll(s.String(), "{ {", "{{"), "{{")
			return err
		})
		if err != nil {
			b.t.Fatal(err)
		}
	}
	return left
}

// All tags of a file of Writer and of Chrome are found: alone in a paragraph, in a table, inside a line, bold
// and with spaced letters. Only those that share a run of text with other words stay in the text.
func TestImport_TagsOfWriters(t *testing.T) {
	want := []string{
		`signature "" 1 [] 1`,
		`text "ИНН" 2 [] 1`,
		`text "Tax id" 1 [] 1`,
		`text "Адрес" 1 [] 1`,
		`date "" 1 [] 1`,
		`text "fio" 1 [] 1`,
		`number "" 1 [] 1`,
		`initials "" 1 [] 1`,
		`checkbox "agree" 1 [] 1`,
		`select "" 1 [да;нет] 1`,
		`phone "" 1 [] 1`,
		`stamp "" 2 [] 1`,
		`image "photo" 1 [] 1`,
		`file "scan" 1 [] 1`,
		`multiple "" 1 [a;b;c] 1`,
		`radio "size" 1 [S;M] 2`,
	}
	b := newBench(t)
	for name, places := range map[string]map[int][2]float64{ // points from the top left of the page, by field
		"writer-tags.pdf": {5: {70.8, 235.6}, 6: {303.4, 264.1}},
		"chrome-tags.pdf": {5: {71.0, 233.1}, 6: {302.3, 261.6}},
	} {
		template, report := b.importFile(name)
		content := template.Content
		var got []string
		for _, f := range content.Fields {
			got = append(got, summary(content, f))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: fields\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
			continue
		}
		if len(content.Roles) != 2 || content.Roles[0].Name != "Клиент" || report.Summary.TagFields != len(want) {
			t.Errorf("%s: roles %+v, %d tag fields", name, content.Roles, report.Summary.TagFields)
		}
		for n, at := range places {
			p := content.Fields[n].Places[0]
			if x, y := p.X*595, p.Y*842; math.Abs(x-at[0]) > 1 || math.Abs(y-at[1]) > 1 {
				t.Errorf("%s: field %d at %.1f, %.1f, want %v", name, n, x, y, at)
			}
		}
		// The date and fio stand in a line of text, the two radio buttons behind their words.
		if left := b.tagsLeft(content); left != 4 {
			t.Errorf("%s: %d tags left in the text, want 4", name, left)
		}
	}
}

// The form of a file of Writer, whose appearances are empty: the values become those of the fields.
func TestImport_FormOfWriter(t *testing.T) {
	template, _ := newBench(t).importFile("writer-form.pdf")
	content := template.Content

	var got []string
	for _, f := range content.Fields {
		got = append(got, fmt.Sprintf("%s = %v", summary(content, f), f.Default))
	}
	want := []string{
		`text "client.name" 1 [] 1 = Ann Example`,
		`text "city" 1 [] 1 = `,
		`text "notes" 1 [] 1 = Первая строка`,
		`checkbox "agree" 1 [] 1 = true`,
		`checkbox "news" 1 [] 1 = false`,
		`radio "size" 1 [small;medium;large] 3 = medium`,
		`select "country" 1 [Germany;Россия] 1 = Germany`,
		`multiple "days" 1 [Mon;Tue;Wed] 1 = [Mon]`,
		`select "colour" 1 [red;blue] 1 = red`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("fields\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if problems := content.CheckShape(); len(problems) > 0 {
		t.Errorf("the form cannot be stored: %+v", problems)
	}
}
