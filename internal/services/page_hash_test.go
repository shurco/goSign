package services

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPageHash(t *testing.T) {
	const page = "5a18b85d-e581-462c-903d-8ed00432fd39"
	dir := t.TempDir()
	if err := os.CopyFS(filepath.Join(dir, "pages"), os.DirFS("../../fixtures/pages")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "0.pdf"), []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := os.ReadFile(filepath.Join(dir, "pages", page, "0.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	pageHash := PageHash(filepath.Join(dir, "pages"))

	want := sha256.Sum256(file)
	if got, err := pageHash(t.Context(), page); err != nil || !slices.Equal(got, want[:]) {
		t.Errorf("hash = %x, %v, want %x", got, err, want)
	}
	for _, id := range []string{
		"", ".", "..", "../pages/" + page, page + "/", strings.ToUpper(page), "{" + page + "}", "urn:uuid:" + page,
		strings.ReplaceAll(page, "-", ""), "00000000-0000-4000-8000-000000000000",
	} {
		if got, err := pageHash(t.Context(), id); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%q: %x, %v, want fs.ErrNotExist", id, got, err)
		}
	}
}
