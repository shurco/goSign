package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"github.com/signintech/gopdf"
)

// FillFieldsInput input data for filling fields
type FillFieldsInput struct {
	PDFPath string
	Fields  map[string]string // field_name -> value
}

// FillFields fills PDF fields with values using gopdf
func FillFields(input FillFieldsInput) ([]byte, error) {
	// Read original PDF
	data, err := os.ReadFile(input.PDFPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read PDF: %w", err)
	}

	// If no fields to fill, return original
	if len(input.Fields) == 0 {
		return data, nil
	}

	// Parse form fields from PDF to get their positions
	fields, err := ExtractFormFields(ExtractFormFieldsInput{PDFPath: input.PDFPath})
	if err != nil || len(fields.Fields) == 0 {
		// If no form fields found, return original
		return data, nil
	}

	// Create field map for quick lookup
	fieldMap := make(map[string]*FormField)
	for i := range fields.Fields {
		fieldMap[fields.Fields[i].Name] = &fields.Fields[i]
	}

	tmpInput, removeTmp, err := tempPDFFile(data, "input")
	if err != nil {
		return nil, fmt.Errorf("failed to write temp PDF: %w", err)
	}
	defer removeTmp()

	// Get page count
	pageResult, err := ExtractPages(ExtractPagesInput{PDFPath: tmpInput})
	if err != nil {
		return data, nil
	}

	pdf := gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	if err := addStandardFonts(&pdf); err != nil {
		return nil, err
	}
	_ = pdf.SetFont(sansFont, "", 10)

	// Import all pages and overlay field values
	for pageNum := 1; pageNum <= pageResult.PageCount; pageNum++ {
		pdf.AddPage()
		tpl := pdf.ImportPage(tmpInput, pageNum, "/MediaBox")
		pdf.UseImportedTemplate(tpl, 0, 0, 0, 0)

		// Overlay field values on this page
		for fieldName, value := range input.Fields {
			if field, exists := fieldMap[fieldName]; exists && field.Page == pageNum {
				// gopdf uses bottom-left origin, PDF form fields use top-left.
				yPos := A4HeightPt - field.Y - field.Height
				pdf.SetXY(field.X, yPos)
				_ = pdf.SetFont(sansFont, "", 10)
				pdf.Cell(nil, value)
			}
		}
	}

	var buf bytes.Buffer
	if _, err := pdf.WriteTo(&buf); err != nil {
		return nil, fmt.Errorf("failed to write filled PDF: %w", err)
	}

	return buf.Bytes(), nil
}

// tempPDFFile writes data to a unique file under os.TempDir(); cleanup removes the file (no-op on write error).
func tempPDFFile(data []byte, prefix string) (path string, cleanup func(), err error) {
	cleanup = func() {}
	file, err := os.CreateTemp("", prefix+"_*.pdf")
	if err != nil {
		return "", cleanup, err
	}
	remove := func() { _ = os.Remove(file.Name()) }
	_, err = file.Write(data)
	if err := errors.Join(err, file.Close()); err != nil {
		remove()
		return "", cleanup, err
	}
	return file.Name(), remove, nil
}
