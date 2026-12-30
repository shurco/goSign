package routes

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/handlers/api"
	"github.com/shurco/gosign/internal/handlers/legacy"
	public "github.com/shurco/gosign/internal/handlers/public"
	"github.com/shurco/gosign/internal/middleware"
)

// APIHandlers contains all API handlers
type APIHandlers struct {
	Documents      *api.DocumentHandler
	SigningLinks   *legacy.SigningLinkHandler
	Templates      *api.TemplateHandler
	Webhooks       *api.WebhookHandler
	Settings       *api.SettingsHandler
	Jobs           *api.JobHandler
	APIKeys        *api.APIKeyHandler
	SigningKeys    *api.SigningKeyHandler
	Stats          *api.StatsHandler
	Events         *api.EventHandler
	Files          *api.FileHandler
	Organizations  *api.OrganizationHandler
	Members        *api.MemberHandler
	Invitations    *api.InvitationHandler
	Users          *api.UserHandler
	I18n           *api.I18nHandler
	Branding       *api.BrandingHandler
	EmailTemplates *api.EmailTemplateHandler
	PublicSigning  *legacy.SignHandler
	Sign           *public.SignHandler
	Embed          *public.EmbedHandler
	Verify         *public.VerifyHandler
}

// APIRoutes configures all API routes.
// The whole HTTP API lives under the /v1 prefix so it can be served
// on a dedicated domain (api.example.com/v1/...). Only infrastructure
// endpoints (/health) and the /embed iframe page stay at the root.
func APIRoutes(c *fiber.App, handlers *APIHandlers) {
	v1 := c.Group("/v1")

	// Auth group (public routes)
	auth := v1.Group("/auth")

	perClient := func(name string, limit int, window time.Duration) fiber.Handler {
		return middleware.RateLimit(name, limit, window, middleware.ClientNetwork)
	}

	// Basic authentication. SignIn has more limits, for wrong passwords.
	auth.Post("/signup", perClient("signup", 20, time.Minute), public.SignUp)
	auth.Post("/signin", perClient("signin", 20, time.Minute), public.SignIn)
	auth.Post("/refresh", middleware.RateLimit("refresh", 20, time.Minute, middleware.RefreshKey), public.RefreshToken)
	auth.Post("/signout", public.SignOut) // the refresh token in the body is the proof

	// Links from emails: the token in the body is the proof
	links := perClient("link", 20, time.Minute)
	auth.Post("/verify-email", links, public.VerifyEmail)
	auth.Post("/change-email", links, public.ChangeEmail)

	// Password management
	password := auth.Group("/password")
	password.Post("/forgot", perClient("forgot", 30, time.Hour), public.ForgotPassword)
	password.Post("/reset", links, public.ResetPassword)

	// Whoever sits at an open session must not guess the password or the code of its user.
	ownSecret := middleware.RateLimit("own_secret", 10, 15*time.Minute, middleware.PrincipalKey)

	// Two-factor authentication (protected routes)
	twoFactor := auth.Group("/2fa", middleware.Protected(), authz.Require(authz.ProfileManage), ownSecret)
	twoFactor.Post("/enable", public.Enable2FA)
	twoFactor.Post("/verify", public.Verify2FA)
	twoFactor.Post("/disable", public.Disable2FA)

	// OAuth routes. A callback needs the state of a start, so the starts limit both.
	oauth := auth.Group("/oauth")
	starts := perClient("oauth", 20, time.Minute)
	oauth.Get("/google", starts, public.GoogleLogin)
	oauth.Get("/google/callback", public.GoogleCallback)
	oauth.Get("/github", starts, public.GitHubLogin)
	oauth.Get("/github/callback", public.GitHubCallback)

	// Requests after the sign-in. Every group of routes has its own counter.
	perPrincipal := func(prefix string) fiber.Handler {
		return middleware.RateLimit("api:"+prefix, 100, time.Minute, middleware.PrincipalKey)
	}

	// Public signing/verification (no authentication)
	v1.Post("/verify/pdf", perClient("verify", 10, time.Minute), handlers.Verify.PDF)
	v1.Get("/verify/documents/:id", perClient("verify_document", 60, time.Minute), handlers.Verify.Document)

	// Public signer-facing API (no authentication)
	signerPages := perClient("signer", 60, time.Minute)
	if handlers.PublicSigning != nil {
		publicAPI := v1.Group("/public", public.KeepPrivate, signerPages)
		handlers.PublicSigning.RegisterRoutes(publicAPI)
	}
	if handlers.Sign != nil {
		handlers.Sign.RegisterRoutes(v1.Group("/sign", public.KeepPrivate, signerPages))
	}

	// Embedded signing iframe (no authentication, root path:
	// customer-facing page, not a versioned API endpoint)
	if handlers.Embed != nil {
		c.Use("/embed", signerPages)
		handlers.Embed.RegisterRoutes(c)
	}

	// Invitations: who has the link sees them without signing in, but must sign in to accept
	if handlers.Invitations != nil {
		v1.Use("/invitations/preview", perClient("invitation", 60, time.Minute))
		v1.Use("/invitations/accept", middleware.Protected(), perPrincipal("/invitations/accept"))
		invitations := v1.Group("/invitations")
		handlers.Invitations.RegisterRoutes(invitations)
	}

	// Protected resource groups. Middleware is attached per group prefix
	// (Group middleware in Fiber is a prefix-scoped Use), so public /v1
	// routes above stay open.
	protected := func(prefix string) fiber.Router {
		return v1.Group(prefix, middleware.Protected(), perPrincipal(prefix))
	}
	// The pages of the settings read a lot, so only changes and test sends have the stricter limit.
	strict := func(prefix string) fiber.Router {
		return v1.Group(prefix, middleware.Protected(), perPrincipal(prefix),
			middleware.RateLimit("write:"+prefix, 10, time.Minute, middleware.WriterKey))
	}

	// Pictures of pages. A signed address needs no sign-in and has no limit of requests, so it comes
	// before the group: a template with 300 pages would use up the limit of its user.
	if handlers.Files != nil {
		v1.Get("/files/:id", handlers.Files.Signed)
		handlers.Files.RegisterRoutes(protected("/files"))
	}

	// Documents API
	if handlers.Documents != nil {
		handlers.Documents.RegisterRoutes(protected("/documents"))
	}

	// The old addresses of /documents (protected)
	if handlers.SigningLinks != nil {
		signingLinks := protected("/signing-links")
		read := authz.Require(authz.DocumentRead)
		signingLinks.Get("/", read, handlers.SigningLinks.List)
		signingLinks.Get("/:submission_id/document", read, handlers.SigningLinks.DownloadCompletedDocument)
		signingLinks.Get("/:submission_id", read, handlers.SigningLinks.Get)
		signingLinks.Post("/", authz.Require(authz.DocumentWrite), handlers.SigningLinks.Create)
	}

	// Templates API
	if handlers.Templates != nil {
		handlers.Templates.RegisterRoutes(protected("/templates"))
	}

	// Organizations of the user
	if handlers.Organizations != nil {
		handlers.Organizations.RegisterRoutes(protected("/organizations"))
	}

	// Members and invitations of the current organization
	if handlers.Members != nil {
		handlers.Members.RegisterRoutes(protected("/members"))
	}

	// Settings of the server (with stricter rate limiting)
	if handlers.Settings != nil {
		handlers.Settings.RegisterRoutes(strict("/server/settings"))
	}

	// Jobs of the server that did not run
	if handlers.Jobs != nil {
		handlers.Jobs.RegisterRoutes(protected("/server/jobs"))
	}

	// Settings of the organization (with stricter rate limiting)
	settings := strict("/settings")
	if handlers.APIKeys != nil {
		handlers.APIKeys.RegisterRoutes(settings.Group("/api"))
	}
	if handlers.SigningKeys != nil {
		handlers.SigningKeys.RegisterRoutes(settings.Group("/signing-keys"))
	}
	if handlers.Webhooks != nil {
		handlers.Webhooks.RegisterRoutes(settings.Group("/webhooks"))
	}
	if handlers.I18n != nil {
		handlers.I18n.RegisterRoutes(settings.Group("/i18n"))
	}
	if handlers.Branding != nil {
		handlers.Branding.RegisterRoutes(settings.Group("/branding"))
	}
	if handlers.EmailTemplates != nil {
		handlers.EmailTemplates.RegisterRoutes(settings.Group("/email/templates"))
	}

	// Stats API
	if handlers.Stats != nil {
		handlers.Stats.RegisterRoutes(protected("/stats"))
	}

	// Events API
	if handlers.Events != nil {
		handlers.Events.RegisterRoutes(protected("/events"))
	}

	// Users API
	if handlers.Users != nil {
		users := protected("/users")
		users.Use("/me/email", ownSecret)
		users.Use("/me/password", ownSecret)
		handlers.Users.RegisterRoutes(users)
	}
}
