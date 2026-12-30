// Package server bootstraps the goSign HTTP API: configuration, storage,
// queries, services, routes, and graceful shutdown. Scheduled maintenance
// (trust lists, GeoLite2 downloads) lives in internal/worker.
package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/assets"
	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/files"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/rpc/workerclient"
	"github.com/shurco/gosign/internal/secrets"
	"github.com/shurco/gosign/pkg/appdir"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/pdf/engine"
	"github.com/shurco/gosign/pkg/storage/postgres"
	"github.com/shurco/gosign/pkg/storage/redis"
	"github.com/shurco/gosign/pkg/utils"
)

// Run starts the HTTP server and blocks until Ctrl+C or SIGTERM.
func Run() error {
	fmt.Print("✍️ Sign documents without stress\n")

	appdir.Init()

	log := logging.Log

	if err := config.Load(); err != nil {
		log.Err(err).Send()
		return err
	}
	cfg := config.Data()

	// directories create
	if err := createDirs(); err != nil {
		log.Err(err).Send()
		return err
	}

	// Ensure embedded assets are available on disk (fonts/images for certificate rendering).
	assetsDir := filepath.Join(appdir.DataDir(), "assets")
	assetPaths, err := assets.EnsureOnDisk(assetsDir)
	if err != nil {
		log.Err(err).Msg("Failed to extract embedded assets")
		return err
	}

	// redis init
	redis.New(context.Background(), cfg.Redis.Address, cfg.Redis.Password)
	if err := redis.Conn.Ping(); err != nil {
		log.Err(err).Send()
		return err
	}
	defer redis.Conn.Close()

	// postgresql init
	pool, err := postgres.New(context.Background(), cfg.Postgres)
	if err != nil {
		log.Err(err).Send()
		return err
	}
	defer pool.Close()

	// migrations are applied externally (scripts/migration or migrate container)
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

	// Internal authenticated gRPC client to worker replicas (lazy connect;
	// the API works without workers, degrading geolocation and health data).
	workerConn, workerClient, err := workerclient.New(cfg.WorkerGRPCAddr, cfg.WorkerGRPCToken)
	if err != nil {
		log.Warn().Err(err).Str("addr", cfg.WorkerGRPCAddr).Msg("Worker gRPC client init failed, worker-backed features are disabled")
	} else {
		defer func() { _ = workerConn.Close() }()
	}

	// Compiling PDFium takes a second or more: once, at the start.
	pdfEngine, err := engine.New(context.Background(), engine.Defaults)
	if err != nil {
		log.Err(err).Send()
		return err
	}
	defer func() { _ = pdfEngine.Close() }()

	app := newApp(deps{
		cfg: cfg, pool: pool, worker: workerClient, assetsDir: assetPaths.Dir, engine: pdfEngine,
		files: files.New(pool, queries.NewSettingQueries(pool), appdir.LcFiles(), time.Now),
	})

	fmt.Printf("├─[🚀] API: http://%s/v1/\n", cfg.HTTPAddr)
	fmt.Printf("└─[🚀] Health: http://%s/health\n", cfg.HTTPAddr)

	ctx, stop := utils.ShutdownContext(context.Background())
	defer stop()

	// Listen on port; a bind failure must terminate the process (fail fast)
	listenErr := make(chan error, 1)
	go func() {
		listenErr <- app.Listen(cfg.HTTPAddr, fiber.ListenConfig{DisableStartupMessage: true})
	}()

	// Wait for a stop signal to gracefully shutdown the server
	select {
	case err := <-listenErr:
		if err != nil {
			log.Err(err).Send()
			return err
		}
		return nil
	case <-ctx.Done():
		fmt.Print("\n✍️ Shutting down server...\n")
		if err := app.ShutdownWithTimeout(utils.ShutdownTimeout); err != nil {
			log.Err(err).Msg("Requests were still running when the shutdown timeout expired")
			// Exit without the deferred pool.Close: it waits for the connections
			// those requests hold, past the point where Docker sends SIGKILL.
			os.Exit(1) //nolint:gocritic // skipping the defers is the point
		}
		return nil
	}
}

func createDirs() error {
	dirs := []string{
		appdir.LcPages(),
		appdir.LcSigned(),
		appdir.LcUploads(),
		appdir.LcTmp(),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", dir, err)
		}
	}
	// Files of people: only the server reads them.
	if err := os.MkdirAll(appdir.LcFiles(), 0700); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", appdir.LcFiles(), err)
	}

	return nil
}
