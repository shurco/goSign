// Package idempotency answers a repeated request that creates something like the first one, by the
// header Idempotency-Key, so that a lost connection does not make a second object.
//
// A key belongs to an organization and is remembered for 24 hours. With the first request the id of
// the object is chosen, before the object is made: a handler takes it with ResourceID and answers with
// the object if it is there already. So an attempt after a crash, or after an error of the server,
// makes nothing twice.
package idempotency

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"hash"
	"io"
	"maps"
	"mime/multipart"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// Header is the request header with the key, ReplayedHeader marks an answer that was stored.
const (
	Header         = "Idempotency-Key"
	ReplayedHeader = "Idempotency-Replayed"
)

const (
	maxKey = 255
	// lease is how long a request holds its key. After it a repeated request runs again, which is safe
	// because of the resource id.
	lease = time.Minute
)

var (
	errBadKey     = fiber.NewError(fiber.StatusBadRequest, "Idempotency-Key is at most 255 printable ASCII characters")
	errReused     = webutil.NewError(fiber.StatusUnprocessableEntity, webutil.CodeIdempotencyKeyReused, "This Idempotency-Key belongs to another request")
	errInProgress = webutil.NewError(fiber.StatusConflict, webutil.CodeIdempotencyInProgress, "The first request with this Idempotency-Key still runs")
)

type resourceKey struct{}

// ResourceID is the id that the object of this request must get, or empty without an Idempotency-Key.
func ResourceID(c fiber.Ctx) string {
	return fiber.Locals[string](c, resourceKey{})
}

// Handler goes after the authorization: a key belongs to the organization of the principal. A request
// without the header passes as it is.
func Handler(pool *pgxpool.Pool) fiber.Handler {
	keys := queries.NewIdempotencyQueries(pool)
	return func(c fiber.Ctx) error {
		key := c.Get(Header)
		if key == "" {
			return c.Next()
		}
		if len(key) > maxKey || strings.IndexFunc(key, func(r rune) bool { return r < ' ' || r > '~' }) >= 0 {
			return errBadKey
		}
		sum, err := requestHash(c)
		if err != nil {
			return err
		}

		orgID := authz.From(c).OrgID
		first, claimed, err := keys.Claim(c.Context(), orgID, key, sum, uuid.NewV4().String(), lease)
		if err != nil {
			return err
		}
		if !claimed {
			return replay(c, first, sum)
		}
		c.Locals(resourceKey{}, first.ResourceID)

		err = c.Next()
		// A refusal is an answer too: it is written now, so that it can be stored.
		if refusal, ok := errors.AsType[*fiber.Error](err); ok && refusal.Code < fiber.StatusInternalServerError {
			err = c.App().ErrorHandler(c, err)
		}

		// The answer is ready, so a failure here is only logged. The key then stays running, and after the
		// lease a repeated request finds the object by its id.
		status := c.Response().StatusCode()
		if err != nil || status >= fiber.StatusInternalServerError {
			if failure := keys.Release(c.Context(), orgID, key, first.LockedUntil); failure != nil {
				log.Error().Err(failure).Msg("Failed to release an idempotency key")
			}
			return err
		}
		if failure := keys.Save(c.Context(), orgID, key, first.LockedUntil, status, c.Response().Body()); failure != nil {
			log.Error().Err(failure).Msg("Failed to store the answer of an idempotency key")
		}
		return nil
	}
}

// replay answers a request whose key another one has.
func replay(c fiber.Ctx, first queries.IdempotentRequest, sum []byte) error {
	if !bytes.Equal(first.RequestHash, sum) {
		return errReused
	}
	if !first.Done {
		return errInProgress
	}
	c.Set(ReplayedHeader, "true")
	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSONCharsetUTF8)
	return c.Status(first.Status).Send(first.Response)
}

// requestHash tells one request from another: who sends it, the route with its parameters, and the body. Of a form it takes the
// fields and the content of the files, because a client makes a new boundary for a repeated one.
//
// The sender is part of it, because an answer can have the links of signers: who gets it again is who the
// journal of the document has named for it.
func requestHash(c fiber.Ctx) ([]byte, error) {
	h := sha256.New()
	p := authz.From(c)
	add(h, p.UserID, p.KeyID, c.Method(), c.Route().Path)
	// The route is the pattern: without these the same key would answer for another object.
	for _, name := range c.Route().Params {
		add(h, "param", name, c.Params(name))
	}

	if len(c.Request().Header.MultipartFormBoundary()) == 0 {
		// As add does, but without a copy of a body that can have tens of megabytes.
		add(h, "body")
		body := c.Body()
		h.Write(binary.BigEndian.AppendUint64(nil, uint64(len(body))))
		h.Write(body)
		return h.Sum(nil), nil
	}

	form, err := c.MultipartForm()
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	for _, name := range slices.Sorted(maps.Keys(form.Value)) {
		for _, value := range form.Value[name] {
			add(h, "field", name, value)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(form.File)) {
		for _, file := range form.File[name] {
			content, err := fileHash(file)
			if err != nil {
				return nil, err
			}
			add(h, "file", name, file.Filename, string(content))
		}
	}
	return h.Sum(nil), nil
}

// add writes every part with its length, so that two lists of parts never give the same bytes.
func add(h hash.Hash, parts ...string) {
	for _, part := range parts {
		h.Write(binary.BigEndian.AppendUint64(nil, uint64(len(part))))
		io.WriteString(h, part) //nolint:errcheck // a hash never fails
	}
}

func fileHash(header *multipart.FileHeader) ([]byte, error) {
	file, err := header.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}
