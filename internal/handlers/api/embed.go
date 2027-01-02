package api

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// The list goes into a header of a page, which a proxy must hold: nginx gives 4 KB to all of them.
const (
	maxEmbedOrigins   = 20
	maxEmbedOriginLen = 100
)

const hostLabel = `[a-z0-9](?:[a-z0-9-]*[a-z0-9])?`

// originPattern is what may be a source of frame-ancestors here: scheme, host and port. https, or
// http for localhost; a mask only for the subdomains of a domain. Nothing else fits, so no address
// can add a source or a directive to the header.
var originPattern = regexp.MustCompile(`^(?:https://(?:\*\.` + hostLabel + `(?:\.` + hostLabel + `)+|` +
	hostLabel + `(?:\.` + hostLabel + `)*)|http://localhost)(?::([1-9][0-9]{0,4}))?$`)

// embedOrigin is the address as it is stored: in small letters and without the port of its scheme.
func embedOrigin(address string) (string, bool) {
	// Before ToLower, which turns İ and the Kelvin sign into ASCII letters of another domain.
	if strings.ContainsFunc(address, func(r rune) bool { return r > unicode.MaxASCII }) {
		return "", false
	}
	origin := strings.ToLower(address)
	match := originPattern.FindStringSubmatch(origin)
	if match == nil || len(origin) > maxEmbedOriginLen {
		return "", false
	}
	if port, _ := strconv.Atoi(match[1]); port > 65535 {
		return "", false
	}
	usual := ":443"
	if strings.HasPrefix(origin, "http:") {
		usual = ":80"
	}
	return strings.TrimSuffix(origin, usual), true
}

// EmbedHandler keeps the sites that may show the signing pages of an organization in a frame.
type EmbedHandler struct {
	signing       *signing.Service
	organizations *queries.OrganizationQueries
}

// NewEmbedHandler creates the handler.
func NewEmbedHandler(service *signing.Service, organizations *queries.OrganizationQueries) *EmbedHandler {
	return &EmbedHandler{signing: service, organizations: organizations}
}

// EmbedSettings are the addresses of the sites that may show the signing pages in a frame.
type EmbedSettings struct {
	Origins []string `json:"origins" validate:"required"` // an empty list forbids it to every site
}

// Get returns the list of the organization
// @Summary Get the sites that may frame the signing page
// @Tags settings
// @Produce json
// @Success 200 {object} EmbedSettings
// @Router /v1/settings/embed [get]
func (h *EmbedHandler) Get(c fiber.Ctx) error {
	origins, err := h.organizations.EmbedOrigins(c.Context(), authz.From(c).OrgID)
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "Embed settings", EmbedSettings{Origins: origins})
}

// Update replaces the list of the organization
// @Summary Set the sites that may frame the signing page
// @Tags settings
// @Accept json
// @Produce json
// @Param body body EmbedSettings true "Scheme, host and port of every site"
// @Success 200 {object} EmbedSettings
// @Failure 400 {object} map[string]any "validation_failed: data.origin is the refused address"
// @Router /v1/settings/embed [put]
func (h *EmbedHandler) Update(c fiber.Ctx) error {
	var req EmbedSettings
	if err := webutil.BindJSON(c, &req); err != nil {
		return err
	}
	if len(req.Origins) > maxEmbedOrigins {
		return webutil.NewError(fiber.StatusBadRequest, webutil.CodeValidationFailed,
			"No more than "+strconv.Itoa(maxEmbedOrigins)+" addresses")
	}
	origins := []string{}
	for _, address := range req.Origins {
		origin, ok := embedOrigin(address)
		if !ok {
			return webutil.NewErrorData(fiber.StatusBadRequest, webutil.CodeValidationFailed,
				"An address is https://host or https://*.domain.tld, with a port if needed; http only for localhost",
				map[string]string{"origin": address})
		}
		if !slices.Contains(origins, origin) {
			origins = append(origins, origin)
		}
	}
	if err := h.organizations.SetEmbedOrigins(c.Context(), authz.From(c).OrgID, origins); err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "Embed settings saved", EmbedSettings{Origins: origins})
}

// RegisterRoutes registers the routes of the setting. An API key has no right to it: whoever holds
// one could let any site show the signing pages.
func (h *EmbedHandler) RegisterRoutes(router fiber.Router) {
	manage := authz.Require(authz.EmbedManage)
	router.Get("/", manage, h.Get)
	router.Put("/", manage, h.Update)
}

// The pages of the web app that open one signing link.
var signingPage = regexp.MustCompile(`^/(?:embed|s)/([^/]+)/?$`)

// FrameAncestors names the sites that may show a page in a frame, for web.Handler: for the signing
// page of a link the addresses of the organization of its document, for every other page none. A
// token that opens nothing gets the answer of an organization without addresses.
func (h *EmbedHandler) FrameAncestors(c fiber.Ctx) []string {
	match := signingPage.FindStringSubmatch(c.Path())
	if match == nil {
		return nil
	}
	orgID, err := h.signing.OrganizationOfToken(c.Context(), match[1])
	var origins []string
	if err == nil && orgID != "" {
		origins, err = h.organizations.EmbedOrigins(c.Context(), orgID)
	}
	if err != nil {
		log.Error().Err(err).Msg("embed: the signing page goes out with no frame")
		return nil
	}
	return origins
}
