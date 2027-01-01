package testutil

import (
	"io/fs"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"

	"github.com/shurco/firmisto/migrations"
)

// SetServerEnv sets the environment that the server and the worker need to start on the test
// database and the test Redis, all but FIRMISTO_SECRET_KEY. The database gets the table that the real
// migrations keep their versions in, with all of them applied: the test library keeps its own.
func SetServerEnv(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatalf("list the migrations: %v", err)
	}
	versions := make([]int64, len(files))
	for i, file := range files {
		if versions[i], err = goose.NumericComponent(file); err != nil {
			t.Fatalf("version of %s: %v", file, err)
		}
	}
	if _, err := pool.Exec(t.Context(), `CREATE TABLE migrate_db_version (version_id bigint, is_applied boolean)`); err != nil {
		t.Fatalf("mark the schema as migrated: %v", err)
	}
	if _, err := pool.Exec(t.Context(),
		`INSERT INTO migrate_db_version SELECT unnest($1::bigint[]), true`, versions); err != nil {
		t.Fatalf("mark the schema as migrated: %v", err)
	}
	for name, value := range map[string]string{
		"POSTGRES_URL":   pool.Config().ConnString(),
		"REDIS_ADDRESS":  testRedisAddr,
		"REDIS_PASSWORD": testRedisPass,
		"JWT_SECRET":     "test-secret",
		"APP_URL":        "https://app.example.com",
	} {
		t.Setenv("FIRMISTO_"+name, value)
	}
}
