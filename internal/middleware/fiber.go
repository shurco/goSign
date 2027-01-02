package middleware

import (
	"bytes"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/compress"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/earlydata"
	"github.com/gofiber/fiber/v3/middleware/etag"
	"github.com/gofiber/fiber/v3/middleware/helmet"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/rs/zerolog"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/idempotency"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

func requestLogger(logger *zerolog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		status := c.Response().StatusCode()

		// ErrorHandler has not run yet, so a returned error is not in the response status.
		if err != nil {
			status = fiber.StatusInternalServerError
			if fiberErr, ok := errors.AsType[*fiber.Error](err); ok {
				status = fiberErr.Code
			}
		}

		// Escalate log level for server errors only.
		event := logger.Info()
		if status >= 500 {
			event = logger.Error()
		}
		event.
			Err(err).
			Str("method", c.Method()).
			Str("path", webutil.LogPath(c)). // never the query string: the sign-in provider sends its code in it
			Str("ip", c.IP()).
			Int("status", status).
			Dur("latency", time.Since(start)).
			Msg("http request")
		return err
	}
}

var errCompressedBody = fiber.NewError(fiber.StatusUnsupportedMediaType, "Send the request without Content-Encoding")

// refuseCompressedBody answers 415 before anything unpacks a request. c.Body(), c.FormFile and
// c.Bind() unpack by this header, each up to BodyLimit: a few KB on the wire would take 51 MB and
// more of memory, also without a sign-in. No client of this server compresses its requests. The
// library joins all Content-Encoding headers into one list, so every one of them is read.
func refuseCompressedBody(c fiber.Ctx) error {
	for _, encoding := range c.Request().Header.PeekAll(fiber.HeaderContentEncoding) {
		if len(encoding) > 0 && !bytes.EqualFold(encoding, []byte("identity")) {
			return errCompressedBody
		}
	}
	return c.Next()
}

// BrokenJSON tells whether a JSON text has what PostgreSQL cannot store. It is for the JSON of a part of a
// form, which refuseBrokenText does not read.
func BrokenJSON(text []byte) bool { return isBrokenText(text) || hasZeroEscape(text) }

var errBrokenText = fiber.NewError(fiber.StatusBadRequest, "The request has a zero byte or broken UTF-8")

// refuseBrokenText answers 400 to a text that PostgreSQL cannot store, or the query would fail
// with an error of the server: a zero byte in the query or in a JSON body, or broken UTF-8 in the
// query. In a JSON body the decoder replaces broken UTF-8. In the path it answers 404: no object
// has such an id or name.
func refuseBrokenText(c fiber.Ctx) error {
	if isBrokenText([]byte(c.Path())) {
		return fiber.ErrNotFound
	}
	for name, value := range c.Request().URI().QueryArgs().All() {
		if isBrokenText(name) || isBrokenText(value) {
			return errBrokenText
		}
	}

	if hasUnparsedBody(c) {
		body := c.Body()
		// A form carries files as they are. JSON never begins so, whatever its Content-Type says.
		isForm := bytes.HasPrefix(body, []byte("--"))
		if !isForm && hasZeroEscape(body) {
			return errBrokenText
		}
	}
	return c.Next()
}

// hasUnparsedBody is false where c.Body() does harm. The server has already parsed a form of a
// known length, and c.Body() builds it again in memory.
func hasUnparsedBody(c fiber.Ctx) bool {
	header := &c.Request().Header
	length := header.ContentLength() // -1: in chunks
	if length == 0 || header.IsGet() || header.IsHead() {
		return false
	}
	isParsedForm := length > 0 && len(header.ContentEncoding()) == 0 && len(header.MultipartFormBoundary()) > 0
	return !isParsedForm
}

func isBrokenText(text []byte) bool {
	return !utf8.Valid(text) || bytes.IndexByte(text, 0) >= 0
}

// hasZeroEscape finds \u0000 in JSON. After an odd number of backslashes it is ordinary text:
// in \\u0000 the first one escapes the second.
func hasZeroEscape(body []byte) bool {
	for {
		before, after, found := bytes.Cut(body, []byte(`\u0000`))
		if !found {
			return false
		}
		if (len(before)-len(bytes.TrimRight(before, `\`)))%2 == 0 {
			return true
		}
		body = after
	}
}

// isDownload is true for the files that are downloaded, which can be too large for the memory, see
// files.Download. The pictures of pages have a variant.
func isDownload(c fiber.Ctx) bool {
	const prefix = "/v1/files/" // the router does not look at the case of letters
	path := c.Path()
	return len(path) > len(prefix) && strings.EqualFold(path[:len(prefix)], prefix) && c.Query("variant") == ""
}

// Fiber applies common middleware to the Fiber app.
// With FIRMISTO_CORS_ALLOWED_ORIGINS (or dev defaults when FIRMISTO_DEV_MODE), credentialed
// cross-origin requests are allowed for those origins only. Otherwise credentials are off
// so Fiber v3 accepts the default wildcard AllowOrigins.
func Fiber(a *fiber.App, log *logging.Logger, cfg *config.Config) {
	corsCfg := cors.Config{
		AllowHeaders: []string{
			"Origin",
			"Content-Type",
			"Accept",
			"Authorization",
			"X-API-Key",
			idempotency.Header,
		},
		AllowMethods: []string{
			"GET",
			"POST",
			"PUT",
			"PATCH",
			"DELETE",
			"OPTIONS",
		},
		// Retry-After: the web app shows when to try again.
		ExposeHeaders: []string{fiber.HeaderRetryAfter, idempotency.ReplayedHeader},
	}
	// Credentialed CORS requires an explicit allow-list; without one we fall back
	// to Fiber v3's default wildcard origin (no credentials).
	if len(cfg.CORSAllowedOrigins) > 0 {
		corsCfg.AllowCredentials = true
		corsCfg.AllowOrigins = cfg.CORSAllowedOrigins
	}

	a.Use(
		clientIP(log.Logger, cfg.TrustedProxies), // first: the others call c.IP()

		cors.New(corsCfg),
		earlydata.New(),
		helmet.New(),
		etag.New(etag.Config{Next: isDownload}), // it would read the whole file into memory

		compress.New(compress.Config{
			Next:  isDownload, // an archive is compressed already
			Level: compress.LevelBestSpeed,
		}),

		requestLogger(log.Logger),

		recover.New(),

		refuseCompressedBody, // for every route: nothing before it reads the body
	)

	// Only the API: the page of a customer may add a parameter in another encoding to /embed.
	a.Use("/v1", refuseBrokenText)
}
