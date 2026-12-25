package testutil

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SetServerEnv sets the environment that the server and the worker need to start on the test
// database and the test Redis, all but GOSIGN_SECRET_KEY. The database gets the table that the real
// migrations keep their version in.
func SetServerEnv(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	if _, err := pool.Exec(t.Context(), `CREATE TABLE migrate_db_version ()`); err != nil {
		t.Fatalf("mark the schema as migrated: %v", err)
	}
	for name, value := range map[string]string{
		"POSTGRES_URL":   pool.Config().ConnString(),
		"REDIS_ADDRESS":  testRedisAddr,
		"REDIS_PASSWORD": testRedisPass,
		"JWT_SECRET":     "test-secret",
		"APP_URL":        "https://app.example.com",
	} {
		t.Setenv("GOSIGN_"+name, value)
	}
}
