package pdfimport

import (
	"fmt"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/detect"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// These tests need no database.

func aTag(kind, name string, options ...string) detect.Tag {
	return detect.Tag{Type: kind, Name: name, Options: options, Area: engine.Box{X: 0.1, Y: 0.1, W: 0.1, H: 0.02}}
}

var a4 = engine.Size{W: 612, H: 792}

// Tags with one name are one field, and all fields of a request have a limit of places together.
func TestCollector_Places(t *testing.T) {
	c := newCollector(everything, docform.MaxFields, nil)
	for i := range maxPlaces {
		if code := c.addTag(aTag("initials", "in"), a4); code != "" {
			t.Fatalf("tag %d: %s", i, code)
		}
	}
	if code := c.addTag(aTag("initials", "in"), a4); code != detect.ProblemTooManyFields {
		t.Errorf("one place more: %q", code)
	}
	if want := maxPlaces / docform.MaxPages; len(c.fields) != want {
		t.Errorf("%d fields, want %d", len(c.fields), want)
	}
}

func TestCollector_Choices(t *testing.T) {
	c := newCollector(everything, docform.MaxFields, nil)
	options := make([]string, 400)
	for i := range options {
		options[i] = fmt.Sprint(i)
	}
	for i := range maxChoices / len(options) {
		if code := c.addTag(aTag("select", "", options...), a4); code != "" {
			t.Fatalf("tag %d: %s", i, code)
		}
	}
	if code := c.addTag(aTag("select", "", options...), a4); code != detect.ProblemTooManyFields {
		t.Errorf("more choices: %q", code)
	}
}

// A form with more choices than a request takes stays a part of its pages.
func TestImport_FormOfTooManyChoices(t *testing.T) {
	var choices strings.Builder
	for i := range 30 {
		fmt.Fprintf(&choices, "(c%d) ", i)
	}
	objects := []string{"[" + choices.String() + "]"}
	for i := range 400 {
		x, y := float64(20+i%10*55), float64(760-i/10*14)
		objects = append(objects, testpdf.Widget(x, y, x+50, y+10, fmt.Sprintf("/FT /Ch /T (f%d) /Opt 4 0 R", i)))
	}
	file := testpdf.AcroForm(testpdf.Page{W: 612, H: 792}, objects...).Build()

	i := &Importer{engine: testpdf.Engine(t)}
	fields, skipped, err := i.formFields(t.Context(), file, newCollector(everything, docform.MaxFields, nil))

	if err != nil || !skipped || len(fields) != 0 {
		t.Errorf("%d fields, skipped %v, %v, want the form skipped", len(fields), skipped, err)
	}
}

// A role_id wins over the place in the list: with the ids "2" and "1", signer=1 is the signer "1".
func TestSignerOf_IDFirst(t *testing.T) {
	roles := []docform.Role{{ID: "2", Name: "2"}, {ID: "1", Name: "1"}}
	for ref, want := range map[string]int{"1": 1, "2": 0} {
		if grown, at := signerOf(roles, ref); at != want || len(grown) != len(roles) {
			t.Errorf("signer=%s: %d of %d roles, want %d", ref, at, len(grown), want)
		}
	}
}

func TestRefused_Budget(t *testing.T) {
	if err := refused(engine.ErrTooManyFields); err != errTooLarge {
		t.Errorf("refused = %v, want %v", err, errTooLarge)
	}
}
