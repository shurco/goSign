package server

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/migrations"
)

// Migrate applies the migrations built into the program ("up"), or lists them ("status").
func Migrate(command string) error {
	return withDatabase(func(ctx context.Context, pool *pgxpool.Pool) error {
		return migrate(ctx, pool, command, os.Stdout)
	})
}

func migrate(ctx context.Context, pool *pgxpool.Pool, command string, out io.Writer) error {
	// Through the pool, which understands every parameter of FIRMISTO_POSTGRES_URL.
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS,
		goose.WithTableName(queries.SchemaTable), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return err
	}

	switch command {
	case "up":
		applied, err := provider.Up(ctx)
		if err != nil {
			return err
		}
		for _, result := range applied {
			_, _ = fmt.Fprintln(out, result)
		}
		// A database of a newer Firmisto has nothing pending either.
		if err := queries.CheckSchema(ctx, pool); err != nil {
			return err
		}
		if len(applied) == 0 {
			_, _ = fmt.Fprintln(out, "the database is up to date")
		}
	case "status":
		states, err := provider.Status(ctx)
		if err != nil {
			return err
		}
		for _, state := range states {
			_, _ = fmt.Fprintf(out, "%-8s %s\n", state.State, state.Source.Path)
		}
	default:
		return fmt.Errorf("unknown command %q, want up or status", command)
	}
	return nil
}
