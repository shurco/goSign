package pdf

import (
	"os"
	"testing"
)

func TestExtractPages(t *testing.T) {
	sample := writeTempPDFPath(t, 1)
	tests := []struct {
		name      string
		input     ExtractPagesInput
		wantPages int
		wantErr   bool
	}{
		{
			name: "extract pages from valid PDF",
			input: ExtractPagesInput{
				PDFPath: sample,
			},
			wantPages: 1,
			wantErr:   false,
		},
		{
			name: "non-existent PDF returns error",
			input: ExtractPagesInput{
				PDFPath: "testdata/nonexistent.pdf",
			},
			wantPages: 0,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Skip if test file doesn't exist and test doesn't expect error
			if _, err := os.Stat(tt.input.PDFPath); os.IsNotExist(err) && !tt.wantErr {
				t.Skip("Test PDF file not found")
			}

			result, err := ExtractPages(tt.input)
			if !assertErrorWants(t, err, tt.wantErr) {
				return
			}

			if !tt.wantErr && result.PageCount != tt.wantPages {
				t.Errorf("ExtractPages() got %d pages, want %d", result.PageCount, tt.wantPages)
			}
		})
	}
}

func TestExtractFormFields(t *testing.T) {
	sample := writeTempPDFPath(t, 1)
	tests := []struct {
		name       string
		input      ExtractFormFieldsInput
		wantFields bool
		wantErr    bool
	}{
		{
			name: "extract form fields from valid PDF",
			input: ExtractFormFieldsInput{
				PDFPath: sample,
			},
			wantFields: false, // sample.pdf doesn't have form fields
			wantErr:    false,
		},
		{
			name: "non-existent PDF returns empty fields",
			input: ExtractFormFieldsInput{
				PDFPath: "testdata/nonexistent.pdf",
			},
			wantFields: false,
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ExtractFormFields(tt.input)
			if !assertErrorWants(t, err, tt.wantErr) {
				return
			}

			if !tt.wantErr {
				hasFields := len(result.Fields) > 0
				if hasFields != tt.wantFields {
					t.Logf("ExtractFormFields() has fields: %v, want: %v", hasFields, tt.wantFields)
				}
			}
		})
	}
}
