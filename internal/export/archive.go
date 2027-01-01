package export

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"time"
)

// archive is the ZIP file that is written, with the checksums of what is in it.
type archive struct {
	zip  *zip.Writer
	now  time.Time
	sums bytes.Buffer // SHA256SUMS
}

func newArchive(w io.Writer) *archive { return &archive{zip: zip.NewWriter(w), now: time.Now()} }

// add writes one file and its line of SHA256SUMS. A PDF and a picture are compressed already.
func (a *archive) add(name string, data []byte) error {
	method := zip.Deflate
	switch path.Ext(name) {
	case ".pdf", ".jpg", ".jpeg", ".png", ".webp":
		method = zip.Store
	}
	w, err := a.zip.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: a.now})
	if err == nil {
		_, err = w.Write(data)
	}
	if err != nil {
		return fmt.Errorf("export: write %s: %w", name, err)
	}
	fmt.Fprintf(&a.sums, "%x  %s\n", sha256.Sum256(data), name)
	return nil
}

func (a *archive) addJSON(name string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("export: %s: %w", name, err)
	}
	return a.add(name, data)
}

// close writes SHA256SUMS, which has every other file, and ends the archive.
func (a *archive) close() error {
	if err := a.add("SHA256SUMS", bytes.Clone(a.sums.Bytes())); err != nil {
		return err
	}
	return a.zip.Close()
}
