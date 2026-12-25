package middleware

import (
	"bytes"
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/compress"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/earlydata"
	"github.com/gofiber/fiber/v3/middleware/etag"
	"github.com/gofiber/fiber/v3/middleware/helmet"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/rs/zerolog"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/utils/webutil"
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
			Str("path", webutil.LogPath(c)). // never the query string: it carries tokens
			Str("ip", c.IP()).
			Int("status", status).
			Dur("latency", time.Since(start)).
			Msg("http request")
		return err
	}
}

// refuseZeroByte answers 400 to a zero byte in the query or in a text of a JSON body:
// PostgreSQL cannot store it and fails the query with an error of the server.
func refuseZeroByte(c fiber.Ctx) error {
	body := c.Body() // of an uploaded form it is a copy, up to the body limit
	// A form carries files as they are. JSON never begins so, whatever its Content-Type says.
	isForm := bytes.HasPrefix(body, []byte("--"))
	if bytes.Contains(c.Request().URI().QueryString(), []byte("%00")) || !isForm && hasZeroEscape(body) {
		return fiber.NewError(fiber.StatusBadRequest, "The request must not contain a zero byte")
	}
	return c.Next()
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

// Fiber applies common middleware to the Fiber app.
// With GOSIGN_CORS_ALLOWED_ORIGINS (or dev defaults when GOSIGN_DEV_MODE), credentialed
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
			"X-Organization-ID",
		},
		AllowMethods: []string{
			"GET",
			"POST",
			"PUT",
			"PATCH",
			"DELETE",
			"OPTIONS",
		},
	}
	// Credentialed CORS requires an explicit allow-list; without one we fall back
	// to Fiber v3's default wildcard origin (no credentials).
	if len(cfg.CORSAllowedOrigins) > 0 {
		corsCfg.AllowCredentials = true
		corsCfg.AllowOrigins = cfg.CORSAllowedOrigins
	}

	a.Use(
		cors.New(corsCfg),
		earlydata.New(),
		helmet.New(),
		etag.New(),

		compress.New(compress.Config{
			Level: compress.LevelBestSpeed,
		}),

		requestLogger(log.Logger),

		recover.New(),

		refuseZeroByte,
	)

	// The web app may live on another origin than the API (app.localhost and
	// api.localhost), where the browser blocks its page images without this.
	a.Use("/drive", func(c fiber.Ctx) error {
		c.Set("Cross-Origin-Resource-Policy", "cross-origin")
		return c.Next()
	})

	// Customer sites frame /embed, and /embed frames the signing page of the web app.
	a.Use("/embed", func(c fiber.Ctx) error {
		c.Response().Header.Del(fiber.HeaderXFrameOptions)
		c.Response().Header.Del("Cross-Origin-Embedder-Policy")
		return c.Next()
	})
}

// rateLimitKey derives a stable rate-limit bucket from the authenticated
// principal (the organization of an API key, or the user) and falls back to the client IP.
func rateLimitKey(c fiber.Ctx) string {
	p := authz.From(c)
	switch p.Kind {
	case authz.KindAPIKey:
		return "apikey:" + p.OrgID
	case authz.KindUser:
		return "user:" + p.UserID
	default:
		return c.IP()
	}
}

// RateLimiter creates rate limiting middleware with customizable limits.
func RateLimiter(max int, duration time.Duration) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:          max,
		Expiration:   duration,
		KeyGenerator: rateLimitKey,
		LimitReached: func(c fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"success": false,
				"message": "Rate limit exceeded. Please try again later.",
			})
		},
	})
}

// APIRateLimiter provides standard rate limiting for API endpoints
// Default: 100 requests per minute per user/API key
func APIRateLimiter() fiber.Handler {
	return RateLimiter(100, time.Minute)
}

// StrictRateLimiter provides stricter rate limiting for sensitive operations
// Default: 10 requests per minute per user/API key
func StrictRateLimiter() fiber.Handler {
	return RateLimiter(10, time.Minute)
}
