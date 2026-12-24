package server

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/storage/postgres"
)

// MakeAdmin makes the user with the given email a server admin.
func MakeAdmin(email string) error {
	if err := config.Load(); err != nil {
		return err
	}

	ctx := context.Background()
	pool, err := postgres.New(ctx, config.Data().Postgres)
	if err != nil {
		return err
	}
	defer pool.Close()

	err = queries.NewUserQueries(pool).PromoteToAdmin(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("no user with email %q (addresses are case-sensitive)", email)
	}
	return err
}
