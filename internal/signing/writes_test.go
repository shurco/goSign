package signing

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// writes finds SQL that changes a table of documents.
var writes = regexp.MustCompile(`(?i)\b(insert\s+into|update|delete\s+from|truncate(\s+table)?|merge\s+into)\s+(only\s+)?("?public"?\.)?"?(document|signer|document_event)"?(\W|$)`)

// Every change needs a transition, an event and the lock of this package.
func TestOnlySigningWrites(t *testing.T) {
	for text, want := range map[string]bool{
		"UPDATE document SET": true, `INSERT INTO "public"."signer" (id)`: true, "delete from\n\tpublic.document_event": true, `TRUNCATE TABLE "document"`: true,
		"SELECT 1 FROM document": false, "UPDATE documents SET": false, "UPDATE document_template SET": false,
	} {
		if got := writes.MatchString(text); got != want {
			t.Fatalf("%q: write = %t, want %t", text, got, want)
		}
	}

	own := 0
	check := func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		found := writes.FindAll(source, -1)
		if filepath.Dir(path) == filepath.Join("..", "signing") {
			own += len(found)
			return nil
		}
		for _, statement := range found {
			t.Errorf("%s has %q: only internal/signing changes documents", path, statement)
		}
		return nil
	}
	for _, root := range []string{"..", filepath.Join("..", "..", "cmd"), filepath.Join("..", "..", "pkg")} {
		if err := filepath.WalkDir(root, check); err != nil {
			t.Fatal(err)
		}
	}
	if own == 0 {
		t.Error("no statement of internal/signing was found, so the search proves nothing")
	}
}
