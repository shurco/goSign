package testutil

import (
	"os"
	"path/filepath"
	"testing"
)

// UseFixtureFiles copies the files of the fixtures into the local storage of the data folder dir.
func UseFixtureFiles(t *testing.T, dir string) {
	t.Helper()

	if err := os.CopyFS(filepath.Join(dir, "lc_files"), os.DirFS(filepath.Join(mustRepoRoot(t), "fixtures", "files"))); err != nil {
		t.Fatalf("copy the files of the fixtures: %v", err)
	}
}
