package server

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/static"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/handlers/api"
	public "github.com/shurco/gosign/internal/handlers/public"
	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/routes"
	"github.com/shurco/gosign/internal/rpc/workerclient"
	workerv1 "github.com/shurco/gosign/internal/rpc/workerv1"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/internal/services/submission"
	"github.com/shurco/gosign/pkg/appdir"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/netguard"
	"github.com/shurco/gosign/pkg/notification"
	"github.com/shurco/gosign/pkg/utils/webutil"
	"github.com/shurco/gosign/pkg/webhook"
)

// deps is what the app needs from outside. Run fills it from the environment,
// tests from a test database.
type deps struct {
	cfg           *config.Config
	pool          *pgxpool.Pool
	worker        workerv1.WorkerServiceClient // nil disables worker-backed features
	assetsDir     string                       // fonts and images for certificate rendering
	notifications *notification.Service
}

// emailInvitation is the submission.InvitationSender of the server.
func emailInvitation(ctx context.Context, orgID, locale, to string, data map[string]any) error {
	return mail.Send(ctx, "invitation", locale, to, mail.Vars{OrgID: orgID, Data: data})
}

// newApp builds the HTTP app with its middleware and routes. It does not listen.
func newApp(d deps) *fiber.App {
	queries.New(d.pool)

	// Initialize query services
	templateQueries := &queries.TemplateQueries{Pool: d.pool}
	organizationQueries := queries.NewOrganizationQueries(d.pool)
	userQueries := queries.NewUserQueries(d.pool)
	brandQueries := queries.NewBrandQueries(d.pool)
	settingQueries := queries.NewSettingQueries(d.pool)

	// Initialize submission repository and service
	submissionRepo := queries.NewSubmissionRepository(d.pool)

	authMailer := services.NewAuthMailer(d.notifications, d.cfg.AppURL)
	public.SetAuthMailer(authMailer)

	// Webhook storage + async delivery (HMAC-signed, retries, auto-disable).
	webhookQueries := queries.NewWebhookQueries(d.pool)
	webhookPolicy := netguard.Public.Allow(d.cfg.AllowedPrivateNets...)
	webhookNotifier := services.NewWebhookNotifier(webhookQueries, webhook.NewDispatcher(3, 30*time.Second, webhookPolicy))

	submissionService := submission.NewService(submissionRepo, emailInvitation, webhookNotifier)

	// web init
	trustedProxies := make([]string, len(d.cfg.TrustedProxies))
	for i, proxy := range d.cfg.TrustedProxies {
		trustedProxies[i] = proxy.String()
	}
	app := fiber.New(fiber.Config{
		BodyLimit:    50 * 1024 * 1024,
		ErrorHandler: webutil.ErrorHandler,
		// c.IP() is the address of the client: see clientIP in internal/middleware.
		TrustProxy:         true,
		TrustProxyConfig:   fiber.TrustProxyConfig{Proxies: trustedProxies},
		ProxyHeader:        fiber.HeaderXForwardedFor,
		EnableIPValidation: true, // without it c.IP() is empty if the header is missing
	})

	middleware.Fiber(app, logging.Log, d.cfg)
	routes.SiteRoutes(app, public.NewHealthHandler(d.worker, queries.NewJobQueries(d.pool)))
	app.Use("/drive/pages", static.New(appdir.LcPages()))
	app.Use("/drive/signed", static.New(appdir.LcSigned()))
	app.Use("/drive/uploads", static.New(appdir.LcUploads()))

	// Completed document builder (filesystem-backed cache).
	completedDoc := &services.CompletedDocumentBuilder{
		Pool:            d.pool,
		TemplateQueries: templateQueries,
		PagesDir:        appdir.LcPages(),
		SignedDir:       appdir.LcSigned(),
		AssetsDir:       d.assetsDir,
	}

	// Geolocation lookups go through the worker over gRPC (best-effort):
	// the worker owns the GeoLite2 database, the server never touches it.
	geoLocator := workerclient.NewGeoLocator(d.worker)

	// Initialize API key repository and service
	apiKeyRepo := queries.NewAPIKeyRepository(d.pool)
	apiKeyService := services.NewAPIKeyService(apiKeyRepo)
	// Required for X-API-Key authentication in middleware.Protected().
	middleware.SetAPIKeyValidator(apiKeyService)

	// Initialize email template queries
	emailTemplateQueries := &queries.EmailTemplateQueries{Pool: d.pool}

	// Initialize API handlers
	apiHandlers := &routes.APIHandlers{
		Submissions:    api.NewSubmissionHandler(submissionRepo, submissionService),
		Submitters:     api.NewSubmitterHandler(submissionRepo, submissionService),
		SigningLinks:   api.NewSigningLinkHandler(d.pool, templateQueries, completedDoc),
		Templates:      api.NewTemplateHandler(templateQueries, &services.TemplateCloner{TemplateQueries: templateQueries, PagesDir: appdir.LcPages()}),
		Webhooks:       api.NewWebhookHandler(webhookQueries, webhookPolicy),
		Settings:       api.NewSettingsHandler(d.notifications, d.worker, settingQueries, userQueries),
		APIKeys:        api.NewAPIKeyHandler(apiKeyService),
		Stats:          api.NewStatsHandler(d.pool),
		Events:         api.NewEventHandler(d.pool),
		Organizations:  api.NewOrganizationHandler(organizationQueries, userQueries),
		Members:        api.NewMemberHandler(organizationQueries, authMailer),
		Invitations:    api.NewInvitationHandler(organizationQueries),
		Users:          api.NewUserHandler(userQueries),
		I18n:           api.NewI18nHandler(),
		Branding:       api.NewBrandingHandler(brandQueries),
		EmailTemplates: api.NewEmailTemplateHandler(emailTemplateQueries),
		PublicSigning:  public.NewPublicSigningHandler(d.pool, templateQueries, d.notifications, completedDoc, geoLocator, webhookNotifier),
		Embed:          public.NewEmbedHandler(submissionRepo),
	}

	routes.APIRoutes(app, apiHandlers)
	routes.NotFoundRoute(app)

	return app
}
