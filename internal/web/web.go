// Package web serves the web app of Firmisto, built into the binary, and sets the headers of its pages.
package web

import (
	"bytes"
	"embed"
	"fmt"
	"html"
	"io/fs"
	"path"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// The build of web/private, copied here before `go build`. Without it only .gitkeep is embedded.
//
//go:embed all:dist
var dist embed.FS

// Dist returns the files of the web app that are in this binary.
func Dist() fs.FS {
	files, _ := fs.Sub(dist, "dist") // fails only on a malformed name
	return files
}

const (
	indexFile = "index.html"
	// immutableDir has the files with a hash of their content in the name.
	immutableDir = "_app/immutable/"
)

const noBuildPage = `<!doctype html><meta charset="utf-8"><title>Firmisto</title></head>
<p>This server was built without the web app. Run <code>bun run build</code> in <code>web/private</code>,
copy <code>web/private/dist</code> to <code>internal/web/dist</code> and build the server again.
For development use <code>bun run dev</code>.</p>
`

// Source is the source code of this build: where it is and which version it is.
type Source struct{ URL, Version string }

// mark puts the source into the head of a page, where the web app reads it for its link.
func (s Source) mark(page []byte) []byte {
	meta := fmt.Sprintf(`<meta name="firmisto-source" content="%s" data-version="%s"></head>`,
		html.EscapeString(s.URL), html.EscapeString(s.Version))
	return bytes.Replace(page, []byte("</head>"), []byte(meta), 1)
}

// Handler answers GET and HEAD with the files of the web app in dist, and with its index.html for
// every other path, which the router of the app handles. /v1 is left to the API.
//
// frame names the sites that may show a path in a frame, as sources of frame-ancestors. Without a
// function or a source, no site may.
//
// source is offered to everybody who opens a page.
func Handler(dist fs.FS, source Source, frame func(c fiber.Ctx) []string) fiber.Handler {
	index, err := fs.ReadFile(dist, indexFile)
	if err != nil {
		index = []byte(noBuildPage)
	}
	index = source.mark(index)

	return func(c fiber.Ctx) error {
		name := strings.TrimPrefix(path.Clean("/"+c.Path()), "/")
		first, _, _ := strings.Cut(name, "/")
		if method := c.Method(); method != fiber.MethodGet && method != fiber.MethodHead || strings.EqualFold(first, "v1") {
			return c.Next()
		}

		body, err := fs.ReadFile(dist, name)
		if err != nil || name == indexFile {
			if strings.HasPrefix(name, immutableDir) {
				return c.Next() // a page in place of a script of an older build would only confuse
			}
			name, body = indexFile, index
		}

		var sites []string
		if frame != nil {
			sites = frame(c)
		}
		setHeaders(c, sites)

		cache := "no-cache"
		if strings.HasPrefix(name, immutableDir) {
			cache = "public, max-age=31536000, immutable"
		}
		c.Set(fiber.HeaderCacheControl, cache)
		c.Type(path.Ext(name))
		return c.Send(body)
	}
}

// setHeaders sends the security headers of the web app, and frame-ancestors for the given sites.
func setHeaders(c fiber.Ctx, sites []string) {
	c.Set(fiber.HeaderXContentTypeOptions, "nosniff")
	c.Set(fiber.HeaderPermissionsPolicy, "camera=(), microphone=(), geolocation=()")

	// A path with a token (webutil.LogPath hides it) sends no referrer: the app and the API are one
	// origin, so every request of such a page would carry the token.
	referrer := "strict-origin-when-cross-origin"
	if webutil.LogPath(c) != c.Path() {
		referrer = "no-referrer"
	}
	c.Set(fiber.HeaderReferrerPolicy, referrer)

	if len(sites) == 0 {
		c.Set(fiber.HeaderContentSecurityPolicy, "frame-ancestors 'none'")
		c.Set(fiber.HeaderXFrameOptions, "SAMEORIGIN") // for a browser without frame-ancestors
	} else {
		c.Set(fiber.HeaderContentSecurityPolicy, "frame-ancestors "+strings.Join(sites, " "))
		c.Response().Header.Del(fiber.HeaderXFrameOptions) // it cannot name other sites
	}

	// helmet isolates every answer. That is for the API: the pages load pictures from other hosts,
	// and the sites of customers load embed.js.
	for _, header := range []string{"Cross-Origin-Embedder-Policy", "Cross-Origin-Opener-Policy", "Cross-Origin-Resource-Policy"} {
		c.Response().Header.Del(header)
	}
}
