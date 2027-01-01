package docform

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestPrefill(t *testing.T) {
	form := Form{Fields: []Field{
		{ID: "f1", Name: "city", Type: TypeText},
		{ID: "f2", Name: "city", Type: TypeText},
		{ID: "f3", Name: "agree", Type: TypeCheckbox},
		{ID: "f4", Name: "sign", Type: TypeSignature},
		{ID: "f5", Name: "day", Type: TypeDate},
	}}

	got, problems := form.Prefill(map[string]any{"city": "Riga", "f3": true, "day": SigningDate})
	var defaults []any
	for _, field := range got.Fields {
		defaults = append(defaults, field.Default)
	}
	if want := []any{"Riga", "Riga", true, nil, SigningDate}; len(problems) > 0 || !slices.Equal(defaults, want) {
		t.Errorf("defaults = %v, problems = %v, want %v", defaults, problems, want)
	}
	if form.Fields[0].Default != nil {
		t.Error("the form of the caller has changed")
	}

	_, problems = form.Prefill(map[string]any{"city": 7.0, "agree": "yes", "sign": "x", "nobody": "x", "": "x", "day": "tomorrow"})
	want := []string{"", "agree", "city", "day", "nobody", "sign"}
	if keys := slices.Sorted(maps.Keys(problems)); !slices.Equal(keys, want) {
		t.Errorf("problems = %v, want the keys %q", problems, want)
	}
}

// false is no answer for any field, but it is not a text. A value counts for every field that gets it.
func TestPrefill_KindAndSize(t *testing.T) {
	form := Form{Fields: []Field{{ID: "f1", Name: "city", Type: TypeText}, {ID: "f2", Name: "city", Type: TypeText}}}

	if _, problems := form.Prefill(map[string]any{"city": false}); problems["city"] == "" {
		t.Errorf("false in a text field: %v", problems)
	}
	if _, problems := form.Prefill(map[string]any{"city": strings.Repeat("a", 3<<20)}); problems[""] == "" {
		t.Errorf("6 MB of values: %v", problems)
	}
}

func TestForm_PrefillByExternalName(t *testing.T) {
	form := Form{Fields: []Field{{ID: "f1", Type: TypeText, Name: "Your name", ExternalName: "client.name"}}}

	filled, problems := form.Prefill(map[string]any{"client.name": "Ann"})

	if len(problems) > 0 || filled.Fields[0].Default != "Ann" {
		t.Errorf("default = %v, problems %v", filled.Fields[0].Default, problems)
	}
}
