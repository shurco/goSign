package export

import (
	"slices"
	"testing"

	"github.com/shurco/gosign/internal/queries"
)

func TestCheck(t *testing.T) {
	got, problems := Check(queries.ExportFilter{From: "2026-01-01", To: "2026-12-31", States: []string{"sent", "completed", "sent"}})
	if len(problems) != 0 || !slices.Equal(got.States, []string{"completed", "sent"}) {
		t.Errorf("filter %+v, problems %v", got, problems)
	}
	for name, f := range map[string]queries.ExportFilter{
		"states": {},
		"from":   {From: "01.01.2026", States: []string{"completed"}},
		"to":     {From: "2026-02-01", To: "2026-01-01", States: []string{"completed"}},
	} {
		if _, problems := Check(f); problems[name] == "" {
			t.Errorf("%+v: no problem of %s, got %v", f, name, problems)
		}
	}
	if _, problems := Check(queries.ExportFilter{States: []string{"pending"}}); problems["states"] == "" {
		t.Error("an unknown state passes")
	}
}
