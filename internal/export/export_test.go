package export

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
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

// What the sender has stored with a document goes with it.
func TestFields_Metadata(t *testing.T) {
	record := fieldsOf(&signing.Archive{Document: &signing.Document{Metadata: map[string]any{"deal": "A-17"}}})
	raw, err := json.Marshal(record)
	if err != nil || !strings.Contains(string(raw), `"metadata":{"deal":"A-17"}`) {
		t.Errorf("fields.json: %v, %s, want the metadata of the document", err, raw)
	}
}
