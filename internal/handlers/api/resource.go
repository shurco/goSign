package api

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/pkg/utils/webutil"
)

const invalidText = "22P02" // the code of PostgreSQL for a value that is not a UUID

// isNotFound reports whether a query failed because the organization has no such object, also
// when the id from the body cannot be the id of anything.
func isNotFound(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return errors.Is(err, pgx.ErrNoRows) || ok && pgErr.Code == invalidText
}

// queryFailure answers a failed query: 404 if the organization has no such object.
func queryFailure(c fiber.Ctx, err error, notFound, failed string) error {
	if isNotFound(err) {
		return webutil.Response(c, fiber.StatusNotFound, notFound, nil)
	}
	log.Error().Err(err).Str("path", webutil.LogPath(c)).Msg(failed)
	return webutil.Response(c, fiber.StatusInternalServerError, failed, nil)
}

// pageParams reads the number and the size of the page from the query.
func pageParams(c fiber.Ctx) (page, pageSize int) {
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil || page < 1 {
		page = 1
	}
	pageSize, err = strconv.Atoi(c.Query("page_size"))
	if err != nil || pageSize < 1 {
		pageSize = 20
	}
	return page, min(pageSize, 100)
}

func pageOf[T any](items []T, total, page, pageSize int) map[string]any {
	return map[string]any{
		"items":       items,
		"total":       total,
		"page":        page,
		"page_size":   pageSize,
		"total_pages": (total + pageSize - 1) / pageSize,
	}
}
