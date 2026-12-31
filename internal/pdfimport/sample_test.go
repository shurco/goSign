package pdfimport

import (
	"os"
	"testing"
)

// The sample of an empty cabinet is uploaded like a file of the user: a refusal or a warning would
// be the first thing a new user sees.
func TestImport_Sample(t *testing.T) {
	data, err := os.ReadFile("../../web/private/static/sample.pdf")
	if err != nil {
		t.Fatal(err)
	}
	b := newBench(t)

	warnings, err := b.importer.Create(t.Context(), org, newTemplate(), upload(data))

	if err != nil || len(warnings) != 0 {
		t.Errorf("warnings = %v, error = %v, want neither", warnings, err)
	}
}
