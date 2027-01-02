package routes

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/handlers/api"
	public "github.com/shurco/firmisto/internal/handlers/public"
	"github.com/shurco/firmisto/internal/middleware"
)

// APIHandlers contains all API handlers
type APIHandlers struct {
	Documents      *api.DocumentHandler
	Batches        *api.BatchHandler
	Templates      *api.TemplateHandler
	Webhooks       *api.WebhookHandler
	WebhookLog     *api.WebhookLogHandler
	Settings       *api.SettingsHandler
	Jobs           *api.JobHandler
	Status         *public.StatusHandler
	APIKeys        *api.APIKeyHandler
	SigningKeys    *api.SigningKeyHandler
	Stats          *api.StatsHandler
	Events         *api.EventHandler
	Files          *api.FileHandler
	Exports        *api.ExportHandler
	Organizations  *api.OrganizationHandler
	Members        *api.MemberHandler
	Invitations    *api.InvitationHandler
	Users          *api.UserHandler
	I18n           *api.I18nHandler
	Branding       *api.BrandingHandler
	EmailTemplates *api.EmailTemplateHandler
	Sign           *public.SignHandler
	Embed          *api.EmbedHandler
	Verify         *public.VerifyHandler
	Idempotency    fiber.Handler // on the routes that create something
}

// APIRoutes configures all API routes.
// The whole HTTP API lives under the /v1 prefix so it can be served
// on a dedicated domain (api.example.com/v1/...). Only infrastructure
// endpoints (/health) and the pages of the web app stay at the root.
func APIRoutes(c *fiber.App, handlers *APIHandlers) {
	v1 := c.Group("/v1")

	// Auth group (public routes)
	auth := v1.Group("/auth")

	perClient := func(name string, limit int, window time.Duration) fiber.Handler {
		return middleware.RateLimit(name, limit, window, middleware.ClientNetwork)
	}

	// Basic authentication. SignIn has more limits, for wrong passwords.
	auth.Post("/signup", perClient("signup", 20, time.Minute), public.SignUp)
	// The first user of a new server: the token from the log is the proof.
	auth.Post("/setup", perClient("setup", 20, time.Minute), public.Setup)
	// The routes that set or read the cookie of the session refuse the pages of other sites.
	auth.Post("/signin", middleware.SameOrigin, perClient("signin", 20, time.Minute), public.SignIn)
	// Every load of a page renews: the access token lives in the memory of the tab alone.
	auth.Post("/refresh", middleware.SameOrigin, middleware.RateLimit("refresh", 60, time.Minute, middleware.RefreshKey), public.RefreshToken)
	auth.Post("/signout", middleware.SameOrigin, public.SignOut) // the refresh token in the cookie is the proof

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

	// The second step of a sign-in: the challenge from the password is the proof. It comes before the
	// group, whose middleware would ask for a sign-in.
	auth.Post("/2fa/challenge", middleware.SameOrigin, perClient("challenge", 20, time.Minute), public.TwoFactorChallenge)

	// Two-factor authentication of the own account (protected routes)
	twoFactor := auth.Group("/2fa", middleware.Protected(), authz.Require(authz.ProfileManage), ownSecret)
	twoFactor.Post("/setup", public.SetupTwoFactor)
	twoFactor.Post("/enable", public.Enable2FA)
	twoFactor.Post("/disable", public.Disable2FA)
	twoFactor.Post("/recovery-codes", public.NewRecoveryCodes)

	// Sign-in through the OpenID Connect provider of the server. The way back binds itself to the
	// browser with a cookie.
	auth.Get("/methods", perClient("methods", 60, time.Minute), public.AuthMethods)
	provider := auth.Group("/oidc")
	provider.Get("/login", perClient("oidc_login", 20, time.Minute), public.OIDCLogin)
	provider.Get("/callback", perClient("oidc_callback", 20, time.Minute), public.OIDCCallback)
	provider.Post("/exchange", middleware.SameOrigin, perClient("oidc_exchange", 20, time.Minute), public.OIDCExchange)

	// Requests after the sign-in. Every group of routes has its own counter.
	perPrincipal := func(prefix string) fiber.Handler {
		return middleware.RateLimit("api:"+prefix, 100, time.Minute, middleware.PrincipalKey)
	}

	// Public signing/verification (no authentication)
	v1.Post("/verify/pdf", perClient("verify", 10, time.Minute), handlers.Verify.PDF)
	v1.Get("/verify/documents/:id", perClient("verify_document", 60, time.Minute), handlers.Verify.Document)

	// Public signer-facing API (no authentication)
	signerPages := perClient("signer", 60, time.Minute)
	if handlers.Sign != nil {
		handlers.Sign.RegisterRoutes(v1.Group("/sign", public.KeepPrivate, signerPages))
	}

	// The signing page for the site of a customer is a page of the web app (internal/web). It has
	// the limit of the signer.
	c.Use("/embed", signerPages)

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
		handlers.Documents.RegisterRoutes(protected("/documents"), handlers.Idempotency)
	}

	// Bulk sends
	if handlers.Batches != nil {
		handlers.Batches.RegisterRoutes(protected("/batches"), handlers.Idempotency)
	}

	// Templates API
	if handlers.Templates != nil {
		handlers.Templates.RegisterRoutes(protected("/templates"), handlers.Idempotency)
	}

	// Export of the whole archive
	if handlers.Exports != nil {
		handlers.Exports.RegisterRoutes(protected("/exports"), handlers.Idempotency)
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

	// What works on the server
	if handlers.Status != nil {
		handlers.Status.RegisterRoutes(protected("/server/status"))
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
	if handlers.Documents != nil {
		handlers.Documents.RegisterSettingsRoutes(settings.Group("/documents"))
	}
	if handlers.WebhookLog != nil {
		handlers.WebhookLog.RegisterRoutes(settings.Group("/webhooks"))
	}
	if handlers.I18n != nil {
		handlers.I18n.RegisterRoutes(settings.Group("/i18n"))
	}
	if handlers.Embed != nil {
		handlers.Embed.RegisterRoutes(settings.Group("/embed"))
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
