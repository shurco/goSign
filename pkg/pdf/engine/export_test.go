package engine

import "github.com/klippa-app/go-pdfium/requests"

// OpenPath lets PDFium itself open a file by its path. Only the test of the sandbox needs it.
func (d *Doc) OpenPath(path string) error {
	_, err := d.pdfium.OpenDocument(&requests.OpenDocument{FilePath: &path})
	return err
}
