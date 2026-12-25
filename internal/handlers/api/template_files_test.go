package api

import (
	"bytes"
	"fmt"
	"sync"
	"testing"
)

// formPDF is a PDF with one field of a form.
func formPDF(field string) []byte {
	var (
		file    bytes.Buffer
		offsets []int
	)
	file.WriteString("%PDF-1.4\n")
	for i, object := range []string{
		"<</Type/Catalog/Pages 2 0 R/AcroForm<</Fields[4 0 R]>>>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 100 100]>>",
		"<</FT/Tx/T(" + field + ")>>",
	} {
		offsets = append(offsets, file.Len())
		fmt.Fprintf(&file, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := file.Len()
	file.WriteString("xref\n0 5\n0000000000 65535 f \n")
	for _, offset := range offsets {
		fmt.Fprintf(&file, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&file, "trailer\n<</Size 5/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", xref)
	return file.Bytes()
}

// Uploads at the same moment may belong to different organizations.
func TestProcessPDF_OwnFields(t *testing.T) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range 200 {
		wg.Go(func() {
			field := fmt.Sprintf("field-%d", i)
			file := formPDF(field)
			<-start
			template := (&TemplateHandler{}).processPDF("x", "", file, nil, nil)
			if len(template.Fields) != 1 || template.Fields[0].Name != field {
				t.Errorf("%s: fields = %+v", field, template.Fields)
			}
		})
	}
	close(start)
	wg.Wait()
}
