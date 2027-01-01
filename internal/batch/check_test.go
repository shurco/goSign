package batch

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/queries"
)

var checkForm = docform.Form{
	Version: docform.Version, Title: "Contract",
	Roles: []docform.Role{{ID: "first", Name: "Worker"}},
	Fields: []docform.Field{
		{ID: "text", Type: docform.TypeText, RoleID: "first", Name: "Position"},
		{ID: "count", Type: docform.TypeNumber, RoleID: "first"},
		{ID: "day", Type: docform.TypeDate, RoleID: "first"},
		{ID: "sign", Type: docform.TypeSignature, RoleID: "first"},
		{ID: "scan", Type: docform.TypeFile, RoleID: "first"},
	},
}

func TestTargets(t *testing.T) {
	var keys []string
	for _, target := range Targets(checkForm) {
		keys = append(keys, target.Key)
	}
	// What only a signer fills is not a target.
	want := []string{"signer.first.name", "signer.first.email", "signer.first.phone", "field.text", "field.count", "field.day"}
	if !slices.Equal(keys, want) {
		t.Errorf("targets %q, want %q", keys, want)
	}
}

func TestCheckMapping(t *testing.T) {
	targets := Targets(checkForm)
	if problems := checkMapping(targets, map[string]int{"signer.first.name": 0, "signer.first.email": 1}, 2); len(problems) > 0 {
		t.Errorf("the contacts alone: %v", problems)
	}
	problems := checkMapping(targets, map[string]int{"signer.first.name": 2, "field.sign": 0, "field.text": -1}, 2)
	want := []string{"mapping.field.sign", "mapping.field.text", "mapping.signer.first.email", "mapping.signer.first.name"}
	if got := slices.Sorted(maps.Keys(problems)); !slices.Equal(got, want) {
		t.Errorf("problems of %q, want %q", got, want)
	}
}

func TestPlanInput(t *testing.T) {
	p := plan{batch: queries.Batch{
		TemplateID: "template", Form: &checkForm, Columns: []string{"name", "email", "position", "count", "day"},
		Mapping: map[string]int{"signer.first.name": 0, "signer.first.email": 1, "field.text": 2, "field.count": 3, "field.day": 4},
	}}

	in, problems := p.input([]string{"Ann", "ann@example.com", "", "1 000,5", "12.01.2027"})
	if len(problems) > 0 {
		t.Fatalf("a good row: %+v", problems)
	}
	if in.Title != "Contract" || in.CopiedFrom != "template" || !in.Send || in.ExpiresAt != nil || in.NoDeadline || in.ReminderDays != nil ||
		len(in.Signers) != 1 || in.Signers[0].Email != "ann@example.com" || in.Signers[0].Delivery != "email" {
		t.Errorf("input %+v", in)
	}
	byID := map[string]any{}
	for _, field := range in.Form.Fields {
		byID[field.ID] = field.Default
	}
	// The empty cell gives nothing.
	if byID["text"] != nil || byID["count"] != 1000.5 || byID["day"] != "2027-01-12" {
		t.Errorf("values %v", byID)
	}
	if checkForm.Fields[1].Default != nil {
		t.Error("the form of the batch has changed")
	}

	_, problems = p.input([]string{"", "ann@example", "x", "many", "2027-13-01", "more"})
	var got []string
	for _, problem := range problems {
		got = append(got, problem.Target+" "+problem.Code)
	}
	want := []string{
		" " + codeTooManyCells, "field.count " + codeInvalidValue, "field.day " + codeInvalidValue,
		"signer.first.email " + codeInvalidEmail, "signer.first.name " + codeRequired,
	}
	if !slices.Equal(got, want) {
		t.Errorf("problems %q, want %q", got, want)
	}
}

func TestPlanInput_Options(t *testing.T) {
	deadline := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	p := plan{batch: queries.Batch{Form: &checkForm, Options: queries.BatchOptions{ExpiresAt: &deadline, ReminderDays: []int{}}}}

	// [] is no reminders, and not those of the organization.
	in, _ := p.input(nil)
	if in.ExpiresAt == nil || !in.ExpiresAt.Equal(deadline) || in.ReminderDays == nil || len(in.ReminderDays) != 0 {
		t.Errorf("deadline %v, reminders %#v", in.ExpiresAt, in.ReminderDays)
	}
}

// A form can have hundreds of fields, and result.csv repeats the errors of 1000 rows.
func TestBounded(t *testing.T) {
	problems := make([]queries.RowError, 500)
	problems[0].Message = strings.Repeat("ф", maxText+1)

	got := bounded(problems)
	if len(got) != maxRowErrors || got[0].Message != strings.Repeat("ф", maxText) {
		t.Errorf("%d errors, the first of %d bytes", len(got), len(got[0].Message))
	}
}

func TestFieldValue(t *testing.T) {
	for _, c := range []struct {
		kind, cell string
		want       any
	}{
		{docform.TypeCheckbox, "Да", true},
		{docform.TypeCheckbox, "0", false},
		{docform.TypeCheckbox, "maybe", "maybe"},
		{docform.TypeNumber, "1,5", 1.5},
		{docform.TypeDate, "2027-01-12", "2027-01-12"},
		{docform.TypeText, "1,5", "1,5"},
	} {
		if got := fieldValue(docform.Field{Type: c.kind}, c.cell); got != c.want {
			t.Errorf("%s %q: %#v, want %#v", c.kind, c.cell, got, c.want)
		}
	}
	got, _ := fieldValue(docform.Field{Type: docform.TypeMultiple}, "a; b;").([]any)
	if !slices.Equal(got, []any{"a", "b"}) {
		t.Errorf("multiple: %#v", got)
	}
}
