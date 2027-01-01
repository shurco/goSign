package session

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/middleware"
)

// setCookie puts the refresh token in the browser; an expiry in the past takes it away. Scripts cannot
// read it, and a browser sends it only to the API and only from this site. Over https it never travels
// over http.
func setCookie(c fiber.Ctx, value string, expires time.Time) {
	c.Cookie(&fiber.Cookie{
		Name:     middleware.RefreshCookie,
		Value:    value,
		Path:     "/v1",
		Expires:  expires,
		HTTPOnly: true,
		SameSite: fiber.CookieSameSiteStrictMode,
		Secure:   strings.HasPrefix(config.Data().AppURL, "https://"),
	})
}
