package routes

import (
	"github.com/gofiber/fiber/v3"

	handlers "github.com/shurco/gosign/internal/handlers/public"
	"github.com/shurco/gosign/internal/openapi"
)

// SiteRoutes wires public site endpoints.
func SiteRoutes(c *fiber.App, health *handlers.HealthHandler) {
	c.Get("/health", health.Health)
	c.Get("/v1/openapi.json", openapi.Handler)
}
