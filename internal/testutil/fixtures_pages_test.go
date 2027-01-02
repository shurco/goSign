package testutil

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/preview"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// To make the files of the fixtures again: go test ./internal/testutil -run TestFixtures_Generate -update
var update = flag.Bool("update", false, "write fixtures/files and the rows of its files")

// The pages of the example template are empty A4 sheets of one color each, drawn here, so that the
// repository has no document and no picture of unknown origin.
var fixturePages = []struct {
	page, preview, thumb string // ids
	color                string // red, green and blue
}{
	{"5a18b85d-e581-462c-903d-8ed00432fd39", "b1f0c7a2-4a3e-4c55-9d5b-6a0f3a1c2e11", "c2a91d34-7b1f-4e8a-a6c3-9d2e4f5a6b12", "1 0.95 0.95"},
	{"62ce3aa9-145e-4d56-a58e-b0b0e1afa589", "d3b82e45-8c20-4f9b-b7d4-0e3f5a6b7c13", "e4c93f56-9d31-40ac-88e5-1f406b7c8d14", "1 1 0.95"},
	{"82255e6c-36f2-4518-b5e6-ed398180842f", "f5da4067-ae42-41bd-99f6-20517c8d9e15", "06eb5178-bf53-42ce-aa07-31628d9eaf16", "0.95 1 0.96"},
}

func TestFixtures_Generate(t *testing.T) {
	if !*update {
		t.Skip("run with -update to write the files")
	}
	root := mustRepoRoot(t)
	migration := filepath.Join(root, "fixtures", "migration", "20241030000001_test_users.sql")
	sql, err := os.ReadFile(migration)
	if err != nil {
		t.Fatal(err)
	}
	// write stores the file of a row and puts its hash, size and measures into the row.
	write := func(id string, data []byte, mime string, width, height int) {
		t.Helper()
		path := filepath.Join(root, "fixtures", "files", AdminUser.OrganizationID, id[:2], id)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		row := regexp.MustCompile(`(\('` + id + `',.*'\\x)[0-9a-f]{64}', \d+, '[a-z/]+', \d+, \d+\)`)
		if !row.Match(sql) {
			t.Fatalf("no row of the file %s in %s", id, migration)
		}
		sql = row.ReplaceAll(sql, fmt.Appendf(nil, `${1}%x', %d, '%s', %d, %d)`, sha256.Sum256(data), len(data), mime, width, height))
	}

	for _, p := range fixturePages {
		page := testpdf.Build(testpdf.Page{W: 595, H: 842, Content: p.color + " rg 0 0 595 842 re f"})
		write(p.page, page, "application/pdf", 595, 842)
		// the resolutions of an upload: 150 dpi, and 18 dpi for a thumbnail of 149 pixels
		for _, picture := range []struct {
			id  string
			dpi int
		}{{p.preview, 150}, {p.thumb, 18}} {
			data, width, height, err := preview.JPEG(t.Context(), testpdf.Engine(t), page, 0, picture.dpi)
			if err != nil {
				t.Fatal(err)
			}
			write(picture.id, data, "image/jpeg", width, height)
		}
	}
	if err := os.WriteFile(migration, sql, 0o644); err != nil {
		t.Fatal(err)
	}
}
