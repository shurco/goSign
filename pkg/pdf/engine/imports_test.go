package engine_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Only the engine may use PDFium. Another user of the library would get its defaults: the disk of the
// host inside the sandbox and no limits.
func TestOnlyEngineImportsPDFium(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	own := 0
	check := func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if !strings.HasPrefix(imported, "github.com/klippa-app/go-pdfium") && !strings.HasPrefix(imported, "github.com/tetratelabs/wazero") {
				continue
			}
			if filepath.Dir(path) == filepath.Join(root, "pkg", "pdf", "engine") {
				own++
				continue
			}
			t.Errorf("%s imports %s: only pkg/pdf/engine runs PDFium", path, imported)
		}
		return nil
	}
	for _, dir := range []string{"cmd", "internal", "pkg"} {
		if err := filepath.WalkDir(filepath.Join(root, dir), check); err != nil {
			t.Fatal(err)
		}
	}
	if own == 0 {
		t.Error("no import of pkg/pdf/engine was found, so the search proves nothing")
	}
}
