package server

import (
	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/batch"
	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/export"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/handlers/api"
	public "github.com/shurco/firmisto/internal/handlers/public"
	"github.com/shurco/firmisto/internal/idempotency"
	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/pdfimport"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/routes"
	"github.com/shurco/firmisto/internal/rpc/workerclient"
	workerv1 "github.com/shurco/firmisto/internal/rpc/workerv1"
	"github.com/shurco/firmisto/internal/sealing"
	"github.com/shurco/firmisto/internal/services"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/internal/web"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/netguard"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// Version is the version of this build. main sets it; a test has "dev".
var Version = "dev"

// deps is what the app needs from outside. Run fills it from the environment,
// tests from a test database.
type deps struct {
	cfg    *config.Config
	pool   *pgxpool.Pool
	worker workerv1.WorkerServiceClient // nil disables worker-backed features
	files  *files.Store
	engine *engine.Engine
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

	// web init
	trustedProxies := make([]string, len(d.cfg.TrustedProxies))
	for i, proxy := range d.cfg.TrustedProxies {
		trustedProxies[i] = proxy.String()
	}
	app := fiber.New(fiber.Config{
		BodyLimit:    51 * 1024 * 1024, // a file of 50 MB with the rest of its form
		ErrorHandler: webutil.ErrorHandler,
		// c.IP() is the address of the client: see clientIP in internal/middleware.
		TrustProxy:         true,
		TrustProxyConfig:   fiber.TrustProxyConfig{Proxies: trustedProxies},
		ProxyHeader:        fiber.HeaderXForwardedFor,
		EnableIPValidation: true, // without it c.IP() is empty if the header is missing
	})

	middleware.Fiber(app, logging.Log, d.cfg)
	health := public.NewHealthHandler(d.worker, queries.NewJobQueries(d.pool))
	routes.SiteRoutes(app, health)

	documentQueries := &queries.DocumentQueries{Pool: d.pool}
	signingService := signing.New(d.pool, signing.Options{AppURL: d.cfg.AppURL, Files: d.files})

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

	// The server has memory for the work on one large file, whoever has sent it.
	largeFile := make(chan struct{}, 1)
	signHandler := public.NewSignHandler(signingService, d.files, geoLocator, d.engine, largeFile)
	signingKeys := sealing.NewKeys(d.pool, nil)

	importer := pdfimport.New(d.pool, d.files, d.engine, largeFile)
	embedHandler := api.NewEmbedHandler(signingService, organizationQueries)

	verifyHandler := public.NewVerifyHandler(documentQueries, &queries.TrustQueries{Pool: d.pool}, signingKeys, d.engine, largeFile)
	verifyHandler.NoRevocationCheck, verifyHandler.NoListDownload = !d.cfg.RevocationCheck, !d.cfg.TrustListDownload

	// Initialize API handlers
	apiHandlers := &routes.APIHandlers{
		Documents:      api.NewDocumentHandler(signingService, documentQueries, d.files, importer),
		Batches:        api.NewBatchHandler(batch.New(d.pool, signingService), queries.NewBatchQueries(d.pool)),
		Templates:      api.NewTemplateHandler(templateQueries, importer, d.files),
		Webhooks:       api.NewWebhookHandler(queries.NewWebhookQueries(d.pool), netguard.Public.Allow(d.cfg.AllowedPrivateNets...)),
		WebhookLog:     api.NewWebhookLogHandler(d.pool, len(d.cfg.AllowedPrivateNets) > 0),
		Settings:       api.NewSettingsHandler(d.worker, settingQueries, userQueries),
		Status:         public.NewStatusHandler(health, d.files, signingKeys, d.cfg.AppURL),
		Jobs:           api.NewJobHandler(queries.NewJobQueries(d.pool)),
		APIKeys:        api.NewAPIKeyHandler(apiKeyService),
		SigningKeys:    api.NewSigningKeyHandler(signingKeys),
		Stats:          api.NewStatsHandler(documentQueries),
		Events:         api.NewEventHandler(documentQueries),
		Files:          api.NewFileHandler(d.files, queries.NewFileQueries(d.pool), queries.NewExportQueries(d.pool)),
		Exports:        api.NewExportHandler(export.New(d.pool, d.files, signingService), queries.NewExportQueries(d.pool)),
		Organizations:  api.NewOrganizationHandler(organizationQueries, userQueries),
		Members:        api.NewMemberHandler(organizationQueries),
		Invitations:    api.NewInvitationHandler(organizationQueries),
		Users:          api.NewUserHandler(userQueries, geoLocator),
		I18n:           api.NewI18nHandler(),
		Branding:       api.NewBrandingHandler(brandQueries, d.pool, d.files),
		EmailTemplates: api.NewEmailTemplateHandler(emailTemplateQueries),
		Sign:           signHandler,
		Embed:          embedHandler,
		Verify:         verifyHandler,
		Idempotency:    idempotency.Handler(d.pool),
	}

	routes.APIRoutes(app, apiHandlers)
	// The web app takes every GET that no route above has taken, except under /v1.
	source := web.Source{URL: d.cfg.SourceURL, Version: Version}
	app.Use(web.Handler(web.Dist(), source, embedHandler.FrameAncestors))
	routes.NotFoundRoute(app)

	return app
}
