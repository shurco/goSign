package server

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/storage/postgres"
)

// MakeAdmin makes the user with the given email a server admin.
func MakeAdmin(email string) error {
	return withDatabase(func(ctx context.Context, pool *pgxpool.Pool) error {
		err := queries.NewUserQueries(pool).PromoteToAdmin(ctx, email)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("no user with email %q", email)
		}
		return err
	})
}

// ResetTwoFactor turns 2FA off for the user with the given email, for who has lost the phone and
// the recovery codes. It ends all sessions of the user and sends them an email about it.
func ResetTwoFactor(email string) error {
	return withDatabase(func(ctx context.Context, pool *pgxpool.Pool) error {
		err := queries.NewUserQueries(pool).ResetTwoFactor(ctx, email, func(tx queries.Querier, userID string) error {
			return jobs.Enqueue(ctx, tx, jobs.KindSecurityNotice, jobs.SecurityNotice{UserID: userID, Template: "two_factor_off"}, time.Time{})
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("no user with email %q has 2FA on", email)
		}
		return err
	})
}

// AllAccounts is the argument of UnlinkOIDC for the links of everybody.
const AllAccounts = "--all"

// UnlinkOIDC removes the link to the sign-in provider of the user with the given email, or with
// AllAccounts every link, ends the sessions of those users and returns how many they are. The next
// sign-in through the provider links an account by its email again. It is for a provider that names
// people anew, as a new app registration at Entra ID does.
func UnlinkOIDC(who string) (users int, err error) {
	err = withDatabase(func(ctx context.Context, pool *pgxpool.Pool) error {
		email := who
		if who == AllAccounts {
			email = ""
		}
		users, err = queries.NewUserQueries(pool).UnlinkIdentities(ctx, email)
		if err == nil && users == 0 && email != "" {
			err = fmt.Errorf("no user with email %q is linked to a sign-in provider", email)
		}
		return err
	})
	return users, err
}

// withDatabase runs a command of the operator with a connection to the database of the server.
func withDatabase(run func(ctx context.Context, pool *pgxpool.Pool) error) error {
	if err := config.Load(); err != nil {
		return err
	}

	ctx := context.Background()
	pool, err := postgres.New(ctx, config.Data().Postgres)
	if err != nil {
		return err
	}
	defer pool.Close()

	return run(ctx, pool)
}
