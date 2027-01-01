package server

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/migrations"
)

func TestMigrate_EmbeddedMatchesFolder(t *testing.T) {
	folder := os.DirFS("../../migrations")
	want, err := fs.Glob(folder, "*.sql")
	if err != nil || len(want) == 0 {
		t.Fatalf("read the folder: %v, %d files", err, len(want))
	}
	got, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatalf("read the built-in files: %v", err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("built in: %v, in the folder: %v", got, want)
	}
	for _, name := range want {
		disk, err := fs.ReadFile(folder, name)
		if err != nil {
			t.Fatal(err)
		}
		built, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(built, disk) {
			t.Errorf("%s differs from the folder", name)
		}
	}
}

// The built-in migrations must fill an empty database, and a second run must find nothing to do.
func TestMigrate_EmptyDatabase(t *testing.T) {
	pool := testutil.NewTestDBAt(t, 20240108201452)
	if _, err := pool.Exec(t.Context(), `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatalf("empty the database: %v", err)
	}
	run := func(command string) string {
		t.Helper()
		var out bytes.Buffer
		if err := migrate(t.Context(), pool, command, &out); err != nil {
			t.Fatalf("migrate %s: %v", command, err)
		}
		return out.String()
	}

	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if out := run("status"); strings.Count(out, "pending") != len(files) {
		t.Errorf("status of an empty database:\n%s", out)
	}
	if out := run("up"); strings.Count(out, "\n") != len(files) {
		t.Errorf("up printed:\n%s", out)
	}
	if err := queries.CheckSchema(t.Context(), pool); err != nil {
		t.Errorf("after up: %v", err)
	}
	if out := run("up"); out != "the database is up to date\n" {
		t.Errorf("second up printed:\n%s", out)
	}
	if out := run("status"); strings.Contains(out, "pending") {
		t.Errorf("status after up:\n%s", out)
	}
	if err := migrate(t.Context(), pool, "down", io.Discard); err == nil {
		t.Error("an unknown command was accepted")
	}
}
