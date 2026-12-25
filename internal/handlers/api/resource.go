package api

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/services/submission"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

const (
	invalidText = "22P02"                   // the code of PostgreSQL for a value that is not a UUID
	folderKey   = "template_folder_id_fkey" // the foreign key from a template to its folder
)

var (
	errNoSignerEmail  = fiber.NewError(fiber.StatusConflict, "The signer has no email address")
	errDocumentClosed = webutil.NewError(fiber.StatusConflict, webutil.CodeDocumentClosed, "The signing is already completed, declined, expired or cancelled")
)

// sendFailure answers a failed attempt to put emails to signers into the queue.
func sendFailure(c fiber.Ctx, err error, notFound, failed string) error {
	switch {
	case errors.Is(err, submission.ErrClosed):
		return errDocumentClosed
	case errors.Is(err, submission.ErrNoEmail):
		return errNoSignerEmail
	default:
		return queryFailure(c, err, notFound, failed)
	}
}

// isNotFound reports whether a query failed because the organization has no such object, also
// when the id from the body cannot be the id of anything, or when the folder of a template was
// deleted at the same moment.
func isNotFound(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return errors.Is(err, pgx.ErrNoRows) || ok && (pgErr.Code == invalidText || pgErr.ConstraintName == folderKey)
}

// queryFailure answers a failed query: 404 if the organization has no such object.
func queryFailure(c fiber.Ctx, err error, notFound, failed string) error {
	if isNotFound(err) {
		return webutil.Response(c, fiber.StatusNotFound, notFound, nil)
	}
	log.Error().Err(err).Str("path", webutil.LogPath(c)).Msg(failed)
	return webutil.Response(c, fiber.StatusInternalServerError, failed, nil)
}
