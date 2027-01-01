package files

import (
	"io"
	"mime"
	"slices"

	"github.com/gofiber/fiber/v3"
)

// pictures are what a browser shows. Everything else is a download, SVG too: it can run scripts.
var pictures = []string{"image/jpeg", "image/png", "image/webp"}

// Download answers with a large file as it is read, always as a download. The server closes r.
func Download(c fiber.Ctx, r io.ReadCloser, f File, name string) error {
	download(c, f, name)
	return c.SendStream(r, int(f.Size))
}

// Serve answers with the bytes of a file. name is the one of a download.
func Serve(c fiber.Ctx, data []byte, f File, name string) error {
	// What a signer has attached is never shown, also a picture.
	if f.Kind != KindAttachment && slices.Contains(pictures, f.MIME) {
		headers(c, f)
	} else {
		download(c, f, name)
	}
	return c.Send(data)
}

func headers(c fiber.Ctx, f File) {
	c.Set(fiber.HeaderXContentTypeOptions, "nosniff")
	// The web app may live on another origin than the API.
	c.Set("Cross-Origin-Resource-Policy", "cross-origin")
	c.Set(fiber.HeaderContentType, f.MIME)
}

func download(c fiber.Ctx, f File, name string) {
	headers(c, f)
	// Attachment of Fiber writes a plus for a space.
	c.Set(fiber.HeaderContentDisposition, mime.FormatMediaType("attachment", map[string]string{"filename": name}))
}
