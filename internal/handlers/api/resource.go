package api

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/pkg/utils/webutil"
)

// The codes of PostgreSQL for a value that is not a UUID.
const (
	invalidText      = "22P02"
	invalidCharacter = "22021" // a zero byte, which PostgreSQL refuses before it reads the UUID
)

// isNotFound reports whether a query failed because the organization has no such object, also
// when the id from the body cannot be the id of anything.
func isNotFound(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return errors.Is(err, pgx.ErrNoRows) || ok && (pgErr.Code == invalidText || pgErr.Code == invalidCharacter)
}

// queryFailure answers a failed query: 404 if the organization has no such object.
func queryFailure(c fiber.Ctx, err error, notFound, failed string) error {
	if isNotFound(err) {
		return webutil.Response(c, fiber.StatusNotFound, notFound, nil)
	}
	log.Error().Err(err).Str("path", webutil.LogPath(c)).Msg(failed)
	return webutil.Response(c, fiber.StatusInternalServerError, failed, nil)
}
