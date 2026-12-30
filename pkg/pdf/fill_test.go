package pdf

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFillFields(t *testing.T) {
	tests := []struct {
		name      string
		input     FillFieldsInput
		wantErr   bool
		checkFunc func([]byte) bool
	}{
		{
			name: "empty fields returns original PDF",
			input: FillFieldsInput{
				PDFPath: "testdata/sample.pdf",
				Fields:  map[string]string{},
			},
			wantErr: false,
			checkFunc: func(result []byte) bool {
				return len(result) > 0
			},
		},
		{
			name: "fill single field",
			input: FillFieldsInput{
				PDFPath: "testdata/sample.pdf",
				Fields: map[string]string{
					"name": "John Doe",
				},
			},
			wantErr: false,
			checkFunc: func(result []byte) bool {
				return len(result) > 0
			},
		},
		{
			name: "non-existent PDF returns error",
			input: FillFieldsInput{
				PDFPath: "testdata/nonexistent.pdf",
				Fields: map[string]string{
					"name": "John Doe",
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := os.Stat(tt.input.PDFPath); os.IsNotExist(err) && !tt.wantErr {
				t.Skip("Test PDF file not found")
			}

			result, err := FillFields(tt.input)
			if !assertErrorWants(t, err, tt.wantErr) {
				return
			}
			if !tt.wantErr && tt.checkFunc != nil && !tt.checkFunc(result) {
				t.Errorf("FillFields() result validation failed")
			}
		})
	}
}

func TestMain(m *testing.M) {
	testDataDir := "testdata"
	if err := os.MkdirAll(testDataDir, 0o755); err != nil {
		panic(err)
	}
	testPDFPath := filepath.Join(testDataDir, "sample.pdf")
	if _, err := os.Stat(testPDFPath); os.IsNotExist(err) {
		if b, err := buildTestPDFData(1, "test"); err == nil {
			_ = os.WriteFile(testPDFPath, b, 0o644)
		}
	}
	os.Exit(m.Run())
}
