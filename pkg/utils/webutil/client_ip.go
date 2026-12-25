package webutil

import (
	"net/netip"
	"strings"

	"github.com/gofiber/fiber/v3"
)

// ClientIP extracts the real client IP address from the request.
// It checks X-Forwarded-For and X-Real-IP headers first, then falls back to c.IP().
// The client can write anything into them, so what is not an IP address counts as missing.
func ClientIP(c fiber.Ctx) string {
	// X-Forwarded-For can contain multiple IPs, take the first one
	forwardedFor, _, _ := strings.Cut(c.Get("X-Forwarded-For"), ",")
	for _, header := range []string{forwardedFor, c.Get("X-Real-IP")} {
		if ip, err := netip.ParseAddr(strings.TrimSpace(header)); err == nil {
			return ip.WithZone("").String() // PostgreSQL knows no zones
		}
	}
	return c.IP()
}
