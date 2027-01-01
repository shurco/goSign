package queries

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var DB *Base

// Base aggregates all query structs for convenient access.
type Base struct {
	Pool *pgxpool.Pool

	SystemQueries
	TrustQueries
	TemplateQueries
	UserQueries
	EmailTemplateQueries
	MembershipQueries
	OrganizationQueries
	BrandQueries
	SettingQueries
	SessionQueries
}

// New creates the global DB instance with all query structs.
func New(pool *pgxpool.Pool) {
	DB = &Base{
		Pool:                 pool,
		SystemQueries:        SystemQueries{pool},
		TrustQueries:         TrustQueries{pool},
		TemplateQueries:      TemplateQueries{pool},
		UserQueries:          UserQueries{pool},
		EmailTemplateQueries: EmailTemplateQueries{pool},
		MembershipQueries:    MembershipQueries{pool},
		OrganizationQueries:  OrganizationQueries{pool},
		BrandQueries:         BrandQueries{pool},
		SettingQueries:       SettingQueries{pool},
		SessionQueries:       SessionQueries{pool},
	}
}

// changeOne runs a statement that must find a row, else it gives pgx.ErrNoRows.
func changeOne(ctx context.Context, q Querier, query string, args ...any) error {
	tag, err := q.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// SchemaTable is the table where goose keeps the versions of the applied migrations.
const SchemaTable = "migrate_db_version"

// CheckSchema verifies that database migrations have been applied.
// The server does not apply them itself: `./scripts/migration up` locally,
// `gosign migrate` (the `migrate` compose service) with the image.
func CheckSchema(ctx context.Context, pool *pgxpool.Pool) error {
	var exists bool
	err := pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = $1)`, SchemaTable,
	).Scan(&exists)
	if err != nil {
		return fmt.Errorf("queries: check schema: %w", err)
	}
	if !exists {
		return fmt.Errorf("queries: database schema is not initialized, apply migrations first")
	}
	return nil
}
