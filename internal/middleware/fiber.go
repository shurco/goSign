package middleware

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/compress"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/earlydata"
	"github.com/gofiber/fiber/v3/middleware/etag"
	"github.com/gofiber/fiber/v3/middleware/helmet"
	"github.com/gofiber/fiber/v3/middleware/idempotency"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/rs/zerolog"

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
		idempotency.New(),

		compress.New(compress.Config{
			Level: compress.LevelBestSpeed,
		}),

		requestLogger(log.Logger),

		recover.New(),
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
// principal (API key or user) and falls back to the client IP.
func rateLimitKey(c fiber.Ctx) string {
	auth := GetAuthContext(c)
	if auth != nil {
		switch auth.Type {
		case AuthTypeAPIKey:
			return "apikey:" + auth.UserID
		case AuthTypeJWT:
			return "user:" + auth.UserID
		}
	}
	return c.IP()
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
