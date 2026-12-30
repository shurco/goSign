package files

import (
	"slices"

	"github.com/gofiber/fiber/v3"
)

// pictures are what a browser shows. Everything else is a download, SVG too: it can run scripts.
var pictures = []string{"image/jpeg", "image/png", "image/webp"}

// Serve answers with the bytes of a file. name is the one of a download.
func Serve(c fiber.Ctx, data []byte, f File, name string) error {
	c.Set(fiber.HeaderXContentTypeOptions, "nosniff")
	// The web app may live on another origin than the API.
	c.Set("Cross-Origin-Resource-Policy", "cross-origin")
	if !slices.Contains(pictures, f.MIME) {
		c.Attachment(name)
	}
	c.Set(fiber.HeaderContentType, f.MIME) // after Attachment, which takes the type from the name
	return c.Send(data)
}
