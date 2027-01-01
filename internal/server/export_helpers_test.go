package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil/mailbox"
)

// exported is what the API says about an export.
type exported struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Done   int    `json:"done"`
	Total  int    `json:"total"`
	FileID string `json:"file_id"`
	Size   int64  `json:"size"`
	Error  string `json:"error"`
	URL    string `json:"url"`
}

const completedOnly = `{"states":["completed"]}`

// askExport starts an export and returns it.
func (a accessApp) askExport(t *testing.T, sender auth, body string, headers ...string) exported {
	t.Helper()

	got := a.send(t, sender, http.MethodPost, "/v1/exports", body, headers...)
	if got.status != http.StatusCreated {
		t.Fatalf("export: %d %s", got.status, got.body)
	}
	return answerData[exported](t, answer{status: http.StatusOK, Data: got.Data})
}

func (a accessApp) export(t *testing.T, sender auth, id string) exported {
	t.Helper()
	return answerData[exported](t, a.send(t, sender, http.MethodGet, "/v1/exports/"+id, ""))
}

// download returns the files of the archive by their names, and its bytes.
func (a accessApp) download(t *testing.T, sender auth, e exported) map[string][]byte {
	t.Helper()

	got := a.send(t, sender, http.MethodGet, "/v1/files/"+e.FileID, "")
	if got.status != http.StatusOK || got.header.Get("Content-Type") != "application/zip" ||
		!strings.HasPrefix(got.header.Get("Content-Disposition"), "attachment;") || int64(len(got.body)) != e.Size {
		t.Fatalf("download: %d, %d bytes, %v, want an attachment of %d bytes", got.status, len(got.body), got.header, e.Size)
	}
	reader, err := zip.NewReader(strings.NewReader(got.body), int64(len(got.body)))
	if err != nil {
		t.Fatalf("open the archive: %v", err)
	}
	content := map[string][]byte{}
	for _, file := range reader.File {
		r, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		var data bytes.Buffer
		if _, err := io.Copy(&data, r); err != nil {
			t.Fatalf("read %s: %v", file.Name, err)
		}
		if _, twice := content[file.Name]; twice {
			t.Errorf("%s is twice in the archive", file.Name)
		}
		content[file.Name] = data.Bytes()
	}
	return content
}

// assertSums checks that SHA256SUMS has every other file of the archive with its checksum.
func assertSums(t *testing.T, content map[string][]byte) {
	t.Helper()

	lines := strings.Split(strings.TrimSuffix(string(content["SHA256SUMS"]), "\n"), "\n")
	if len(lines) != len(content)-1 {
		t.Errorf("%d lines in SHA256SUMS for %d files", len(lines), len(content)-1)
	}
	for _, line := range lines {
		want, name, _ := strings.Cut(line, "  ")
		data, found := content[name]
		if sum := sha256.Sum256(data); !found || hex.EncodeToString(sum[:]) != want {
			t.Errorf("SHA256SUMS: %s does not fit", name)
		}
	}
}

// ending returns the names of the archive with the suffix.
func ending(content map[string][]byte, suffix string) (names []string) {
	for name := range content {
		if strings.HasSuffix(name, suffix) {
			names = append(names, name)
		}
	}
	return names
}

// exportMails runs the jobs until the archive is built and its email is sent, and returns those emails.
func exportMails(t *testing.T, mail *mailbox.Mailbox) (found []mailbox.Mail) {
	t.Helper()

	for range 3 {
		for _, m := range mail.Run(t) {
			if strings.Contains(m.Text, mailbox.AppURL+"/settings/exports") {
				found = append(found, m)
			}
		}
	}
	return found
}
