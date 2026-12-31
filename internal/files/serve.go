package files

import (
	"mime"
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
	// What a signer has attached is never shown, also a picture.
	if f.Kind == KindAttachment || !slices.Contains(pictures, f.MIME) {
		// Attachment of Fiber writes a plus for a space.
		c.Set(fiber.HeaderContentDisposition, mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	}
	c.Set(fiber.HeaderContentType, f.MIME)
	return c.Send(data)
}
