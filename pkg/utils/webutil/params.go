package webutil

import (
	"uuid"

	"github.com/gofiber/fiber/v3"
)

// UUIDParam returns the path parameter as a UUID in its canonical form. Any other value
// answers 404: no object has such an id, and PostgreSQL would fail the query with an error.
func UUIDParam(c fiber.Ctx, name string) (string, error) {
	id, err := uuid.Parse(c.Params(name))
	if err != nil {
		return "", fiber.ErrNotFound
	}
	return id.String(), nil
}
