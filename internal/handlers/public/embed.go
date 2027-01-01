package handlers

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// SigningPageAncestors lets every site frame the signing page, and no other page: /embed/:slug
// shows it in a frame on the site of a customer, and frame-ancestors looks at all the ancestors.
func SigningPageAncestors(c fiber.Ctx) []string {
	if strings.HasPrefix(c.Path(), "/s/") {
		return []string{"*"}
	}
	return nil
}

// EmbedHandler handles requests for embedded signing interface
type EmbedHandler struct {
	service *signing.Service
}

// NewEmbedHandler creates new embed handler
func NewEmbedHandler(service *signing.Service) *EmbedHandler {
	return &EmbedHandler{service: service}
}

// view reads the document of the token in the path. It is an error if the signer has nothing more to
// do. A signer whose turn has not come gets the page, which explains it.
func (h *EmbedHandler) view(c fiber.Ctx) (*signing.View, error) {
	view, err := h.service.View(c.Context(), c.Params("slug"))
	switch {
	case err != nil:
		return nil, err
	case view.Status != signing.DocumentSent:
		return nil, fiber.NewError(fiber.StatusGone, "Document "+view.Status)
	case view.Signer.Status == signing.SignerSigned:
		return nil, fiber.NewError(fiber.StatusGone, "Document already signed")
	}
	return view, nil
}

// GetEmbedPage returns HTML page for embedding in iframe
// @Summary Get embeddable signing page
// @Description Returns HTML page that can be embedded in iframe
// @Tags Embed
// @Produce html
// @Param slug path string true "Token of the link"
// @Success 200 {string} string "HTML page"
// @Failure 404 {object} map[string]any "Unknown token"
// @Failure 410 {object} map[string]any "Signed or closed document"
// @Router /embed/{slug} [get]
func (h *EmbedHandler) GetEmbedPage(c fiber.Ctx) error {
	if _, err := h.view(c); err != nil {
		return err
	}
	slug := c.Params("slug") // a known token has only letters, digits, - and _, so it needs no escaping below

	// Minimal wrapper page: iframes the signing portal (/s/:slug) and
	// relays its postMessage events to the customer's parent window.
	html := `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Sign Document</title>
    <style>
        body, html {
            margin: 0;
            padding: 0;
            height: 100%;
            overflow: hidden;
        }
        iframe {
            width: 100%;
            height: 100%;
            border: none;
        }
    </style>
</head>
<body>
    <iframe src="` + config.Data().AppLink("/s/"+slug) + `" allow="camera;microphone"></iframe>
    <script>
        // Send events to parent window
        function notifyParent(event, data) {
            if (window.parent !== window) {
                window.parent.postMessage({
                    source: 'gosign-embed',
                    event: event,
                    data: data
                }, '*');
            }
        }

        // Listen for events from Sign UI
        window.addEventListener('message', function(event) {
            if (event.data && event.data.source === 'gosign-sign') {
                notifyParent(event.data.event, event.data.data);
            }
        });

        // Notify about readiness
        notifyParent('ready', { slug: '` + slug + `' });
    </script>
</body>
</html>`

	c.Set("Content-Type", "text/html")
	return c.SendString(html)
}

// GetEmbedConfig returns configuration for embedding
// @Summary Get embed configuration
// @Description Returns configuration and URLs for embedding
// @Tags Embed
// @Produce json
// @Param slug path string true "Token of the link"
// @Success 200 {object} map[string]any "Embed configuration"
// @Failure 404 {object} map[string]any "Unknown token"
// @Failure 410 {object} map[string]any "Signed or closed document"
// @Router /embed/{slug}/config [get]
func (h *EmbedHandler) GetEmbedConfig(c fiber.Ctx) error {
	view, err := h.view(c)
	if err != nil {
		return err
	}
	slug := c.Params("slug")

	config := map[string]any{
		"slug":       slug,
		"embed_url":  "/embed/" + slug,
		"direct_url": config.Data().AppLink("/s/" + slug),
		"status":     view.Signer.Status,
		"events": []string{
			"ready",
			"opened",
			"field_filled",
			"completed",
			"declined",
			"error",
		},
	}

	return webutil.Response(c, fiber.StatusOK, "Embed configuration retrieved", config)
}

// RegisterRoutes registers routes for embed
func (h *EmbedHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/embed/:slug", h.GetEmbedPage)
	router.Get("/embed/:slug/config", h.GetEmbedConfig)
}
