// Package worker runs the job queue and scheduled maintenance tasks (Adobe
// trust lists, GeoLite2 database updates), and serves internal gRPC requests
// coming from the API server. It opens no public web ports, so the API stays
// the single HTTP entry point.
package worker

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/batch"
	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/export"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/sealing"
	"github.com/shurco/firmisto/internal/secrets"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/internal/webhooks"
	"github.com/shurco/firmisto/internal/worker/handlers"
	"github.com/shurco/firmisto/pkg/appdir"
	"github.com/shurco/firmisto/pkg/geolocation"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/storage/postgres"
	"github.com/shurco/firmisto/pkg/utils"
)

// checkInterval is how often tasks are polled. Each task decides internally
// whether real work is due (trust: daily; GeoLite2: Wednesday/Saturday).
const checkInterval = time.Hour

// lostFilesInterval is how often the worker looks for documents that wait for a file which nobody makes.
const lostFilesInterval = time.Minute

// sweepExportsInterval is how often the worker looks for exports that are too old or that nobody builds.
const sweepExportsInterval = time.Minute

// purgeSessionsInterval is how often the worker deletes the sessions that are closed or expired.
const purgeSessionsInterval = 24 * time.Hour

// Run starts the background worker and blocks until Ctrl+C or SIGTERM.
func Run() error {
	fmt.Print("✍️ Firmisto worker\n")

	appdir.Init()

	log := logging.Log

	if err := config.Load(); err != nil {
		log.Err(err).Send()
		return err
	}
	cfg := config.Data()

	// GeoLite2 database lives here; the volume is shared with the server.
	if err := os.MkdirAll(appdir.Base(), 0755); err != nil {
		log.Err(err).Str("path", appdir.Base()).Msg("Failed to create base directory")
		return err
	}

	pool, err := postgres.New(context.Background(), cfg.Postgres)
	if err != nil {
		log.Err(err).Send()
		return err
	}
	defer pool.Close()

	queries.New(pool)
	if err := queries.CheckSchema(context.Background(), pool); err != nil {
		log.Err(err).Send()
		return err
	}
	if err := secrets.SetKey(cfg.SecretKey); err != nil {
		log.Err(err).Send()
		return err
	}
	if err := queries.CheckSecretKey(context.Background(), pool); err != nil {
		log.Err(err).Send()
		return err
	}

	// The finished files need it, and without it the worker must not start: every such job would fail.
	pdfEngine, err := engine.New(context.Background(), engine.Defaults)
	if err != nil {
		log.Err(err).Send()
		return err
	}
	defer func() { _ = pdfEngine.Close() }()

	ctx, stop := utils.ShutdownContext(context.Background())
	defer stop()

	// The worker owns the GeoLite2 database: it downloads updates and serves
	// IP lookups over gRPC. The reader reloads when a replica swaps the file.
	geoSvc, geoErr := geolocation.NewService(appdir.GeoLite2())
	if geoErr != nil {
		log.Warn().Err(geoErr).Str("path", appdir.GeoLite2()).Msg("GeoLite2 database is not available yet, lookups return empty results until it is downloaded")
	}
	defer func() { _ = geoSvc.Close() }()
	go watchGeoLite2(ctx, geoSvc, log)

	// Internal gRPC endpoint serving requests from the API server.
	svc := newRPCService(pool, geoSvc, log)
	grpcSrv, err := serveGRPC(cfg.WorkerGRPCAddr, cfg.WorkerGRPCToken, svc, log)
	if err != nil {
		log.Err(err).Send()
		return err
	}

	fmt.Printf("├─[🔌] gRPC: %s (internal, requests from the API server)\n", cfg.WorkerGRPCAddr)
	fmt.Printf("└─[⚙️] Maintenance tasks scheduled every %s\n", checkInterval)

	store := files.New(pool, queries.NewSettingQueries(pool), appdir.LcFiles(), time.Now)
	sealer := newSealer(pool, store, pdfEngine, cfg.AppURL)
	exporter := export.New(pool, store, signing.New(pool, signing.Options{AppURL: cfg.AppURL}))
	handlers.Register(handlers.Deps{Sealer: sealer, Exporter: exporter, Files: store})
	go runEvery(ctx, sweepExportsInterval, func() {
		if err := exporter.Sweep(ctx); err != nil && ctx.Err() == nil {
			log.Err(err).Msg("Failed to delete old exports")
		}
	})
	go runEvery(ctx, lostFilesInterval, func() { sealer.MarkLost(ctx) })
	go runEvery(ctx, checkInterval, func() {
		if err := webhooks.Purge(ctx, pool); err != nil && ctx.Err() == nil {
			log.Err(err).Msg("Failed to delete old webhook deliveries")
		}
	})
	go runEvery(ctx, checkInterval, func() {
		if err := queries.NewIdempotencyQueries(pool).Purge(ctx); err != nil && ctx.Err() == nil {
			log.Err(err).Msg("Failed to delete old idempotency keys")
		}
	})
	go runEvery(ctx, checkInterval, func() {
		if err := batch.Purge(ctx, pool); err != nil && ctx.Err() == nil {
			log.Err(err).Msg("Failed to erase the data of old bulk sends")
		}
	})
	go runEvery(ctx, purgeSessionsInterval, func() {
		sessions := queries.SessionQueries{Pool: pool}
		if err := sessions.DeleteEndedSessions(ctx); err != nil && ctx.Err() == nil {
			log.Err(err).Msg("Failed to delete ended sessions")
		}
	})
	// Jobs stop together with gRPC below, so that both fit into utils.ShutdownTimeout.
	jobsStopped := make(chan error, 1)
	go func() {
		defer stop() // without the queue the worker is useless: let the supervisor restart it
		jobsStopped <- jobs.Run(ctx, pool)
	}()

	runEvery(ctx, checkInterval, func() {
		svc.runScheduled(ctx)
	})

	fmt.Print("\n✍️ Shutting down worker...\n")
	stopGRPC(grpcSrv, utils.ShutdownTimeout)
	if err := <-jobsStopped; err != nil {
		log.Err(err).Send()
		return err
	}
	return nil
}

func newSealer(pool *pgxpool.Pool, store *files.Store, e *engine.Engine, appURL string) *sealing.Sealer {
	return sealing.New(pool, store, e, sealing.NewKeys(pool, nil),
		signing.New(pool, signing.Options{AppURL: appURL}), queries.NewSettingQueries(pool), appURL)
}

// geoLite2ReloadInterval is how often each replica checks whether another
// replica replaced the GeoLite2 database file on the shared volume.
const geoLite2ReloadInterval = time.Minute

// watchGeoLite2 reloads the GeoLite2 reader when the file on disk changes.
func watchGeoLite2(ctx context.Context, svc *geolocation.Service, log *logging.Logger) {
	ticker := time.NewTicker(geoLite2ReloadInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := svc.ReloadIfChanged(); err != nil {
				log.Warn().Err(err).Msg("Failed to reload GeoLite2 database")
			}
		}
	}
}

// runEvery executes fn immediately and then on every tick until ctx is done.
func runEvery(ctx context.Context, interval time.Duration, fn func()) {
	fn()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			fn()
		}
	}
}
