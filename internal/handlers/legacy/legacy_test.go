package legacy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The package translates. It reads and changes documents through the packages that check whose they are.
func TestLegacy_NoSQL(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) < 2 {
		t.Fatalf("files = %q, %v", files, err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, word := range []string{"pgx", "database/sql"} {
			if strings.Contains(string(source), word) {
				t.Errorf("%s has %s", file, word)
			}
		}
	}
}
