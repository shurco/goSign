package models

import (
	"encoding/json"
	"strings"
	"testing"
)

// Templates stored before the formula engine was removed still carry its keys.
func TestTemplateField_IgnoresLegacyFormula(t *testing.T) {
	const stored = `{"id":"total","type":"number","required":true,` +
		`"formula":"a + b","calculation_type":"currency",` +
		`"preferences":{"formula":"a + b","currency":"USD"}}`

	var field Field
	if err := json.Unmarshal([]byte(stored), &field); err != nil {
		t.Fatalf("unmarshal legacy field: %v", err)
	}

	out, err := json.Marshal(field)
	if err != nil {
		t.Fatalf("marshal field: %v", err)
	}
	for _, key := range []string{"formula", "calculation_type"} {
		if strings.Contains(string(out), `"`+key+`"`) {
			t.Errorf("legacy key %q is still written: %s", key, out)
		}
	}
	if !field.Required || field.Preferences == nil || field.Preferences.Currency != "USD" {
		t.Errorf("other field data was lost: %s", out)
	}
}
