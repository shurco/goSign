// Package openapi has the description of the public API, which scripts/openapi makes from the
// annotations of the handlers.
package openapi

import (
	_ "embed"

	"github.com/gofiber/fiber/v3"
)

// Spec is the description in OpenAPI 3.1. Do not change the file by hand.
//
//go:embed openapi.json
var Spec []byte

// Handler answers GET /v1/openapi.json. It needs no sign-in: the description has nothing of an organization.
func Handler(c fiber.Ctx) error {
	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSONCharsetUTF8)
	return c.Send(Spec)
}
