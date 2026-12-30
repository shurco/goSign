package pdf

import (
	"fmt"
	"os"

	"github.com/digitorus/pdf"
)

// ExtractPagesInput input data for extracting PDF information
type ExtractPagesInput struct {
	PDFPath string
}

// ExtractPagesResult result of PDF extraction
type ExtractPagesResult struct {
	PageCount int
}

// ExtractPages extracts number of pages from PDF using digitorus/pdf
func ExtractPages(input ExtractPagesInput) (*ExtractPagesResult, error) {
	// Read PDF
	file, err := os.Open(input.PDFPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open PDF: %w", err)
	}
	defer file.Close()

	// Get file size
	stat, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("failed to stat file: %w", err)
	}

	// Parse PDF using digitorus/pdf
	pdfReader, err := pdf.NewReader(file, stat.Size())
	if err != nil {
		return nil, fmt.Errorf("failed to create PDF reader: %w", err)
	}

	pageCount := pdfReader.NumPage()
	return &ExtractPagesResult{
		PageCount: pageCount,
	}, nil
}
