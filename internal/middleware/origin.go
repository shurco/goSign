package middleware

import (
	"net/url"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/config"
)

// SameOrigin refuses a request that a browser sends for a page of another site. A browser names that
// page in Origin on every POST. SameSite=Strict already keeps the cookie of the session away from other
// sites, but not from another origin of the same site, such as a sub-domain; and it does not stop a
// page from signing the person in to an account of its choice. A program sends no Origin.
func SameOrigin(c fiber.Ctx) error {
	origin := c.Get(fiber.HeaderOrigin)
	if origin == "" || ownOrigin(origin, c.Host()) {
		return c.Next()
	}
	return fiber.NewError(fiber.StatusForbidden, "The request comes from another site")
}

// ownOrigin is true for the address the request was sent to, for FIRMISTO_APP_URL, which a proxy may
// hide from the server, and for the origins that may send credentials, see FIRMISTO_CORS_ALLOWED_ORIGINS.
func ownOrigin(origin, host string) bool {
	from, err := url.Parse(origin)
	if err != nil || from.Host == "" {
		return false // "null" too: a sandboxed frame
	}
	cfg := config.Data()
	if strings.EqualFold(from.Host, host) || slices.Contains(cfg.CORSAllowedOrigins, origin) {
		return true
	}
	app, err := url.Parse(cfg.AppURL)
	return err == nil && from.Scheme == app.Scheme && strings.EqualFold(from.Host, app.Host)
}
