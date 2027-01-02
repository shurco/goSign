package queries

import (
	"context"
	"fmt"
	"io/fs"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"

	"github.com/shurco/firmisto/migrations"
)

// SchemaTable is the table where goose keeps the versions of the applied migrations.
const SchemaTable = "migrate_db_version"

// migrateHint is how to apply the migrations with the Docker Compose installation and without it.
const migrateHint = "run `firmisto migrate` (with Docker Compose: docker compose run --rm migrate)"

// CheckSchema verifies that the database has exactly the migrations built into the program.
// The server and the worker do not apply them themselves: `./scripts/migration up` locally,
// `firmisto migrate` (the `migrate` compose service) with the image.
func CheckSchema(ctx context.Context, pool *pgxpool.Pool) error {
	var exists bool
	err := pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = $1)`,
		SchemaTable,
	).Scan(&exists)
	if err != nil {
		return fmt.Errorf("queries: check schema: %w", err)
	}
	if !exists {
		return fmt.Errorf("queries: database schema is not initialized, %s", migrateHint)
	}

	rows, err := pool.Query(ctx, `SELECT version_id FROM `+SchemaTable+` WHERE is_applied AND version_id > 0`)
	if err != nil {
		return fmt.Errorf("queries: check schema: %w", err)
	}
	applied, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return fmt.Errorf("queries: check schema: %w", err)
	}
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		return fmt.Errorf("queries: check schema: %w", err)
	}
	var missing []int64
	for _, file := range files {
		version, err := goose.NumericComponent(file)
		if err != nil {
			return fmt.Errorf("queries: check schema: %s: %w", file, err)
		}
		if i := slices.Index(applied, version); i >= 0 {
			applied = slices.Delete(applied, i, i+1)
		} else {
			missing = append(missing, version)
		}
	}

	// What is left in applied is unknown to this program.
	if len(applied) > 0 {
		return fmt.Errorf("queries: the database has migration %d of a newer Firmisto: run that version, "+
			"or restore a backup made with this one (docs/UPGRADE.md)", slices.Max(applied))
	}
	if len(missing) > 0 {
		return fmt.Errorf("queries: the database schema is older than this Firmisto, %d migration(s) are not applied "+
			"(the first is %d): %s", len(missing), missing[0], migrateHint)
	}
	return nil
}
