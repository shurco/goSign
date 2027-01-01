package appdir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveDataDir(t *testing.T) {
	execDir := "/app/cmd/firmisto"
	got := resolveDataDir(filepath.Join(execDir, "..", "..", "bin"))
	want := filepath.Clean("/app/bin")
	if got != want {
		t.Fatalf("resolveDataDir() = %q, want %q", got, want)
	}
}

func TestInitUsesEnvOverride(t *testing.T) {
	t.Setenv("FIRMISTO_DATA_DIR", "/tmp/firmisto-data")
	Init()
	if got, want := DataDir(), "/tmp/firmisto-data"; got != want {
		t.Fatalf("DataDir() = %q, want %q", got, want)
	}
	os.Unsetenv("FIRMISTO_DATA_DIR")
}
