// Command panel runs the SoloMast Go modular-monolith server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/httpapi"
	"solomast/internal/mcp"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/pgdb"
	"solomast/internal/platform/redact"
	"solomast/internal/worker"
)

const (
	panelVersion        = "0.1.0-dev"
	defaultListenAddr   = "127.0.0.1:8080"
	httpReadHeaderLimit = 10 * time.Second
	shutdownGracePeriod = 10 * time.Second
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "solomast-panel: %v\n", err)
		os.Exit(1)
	}
}

func run(parent context.Context) error {
	ctx, stop := signal.NotifyContext(parent, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := newLogger()
	listenAddr := envOrDefault("SOLOMAST_LISTEN_ADDR", defaultListenAddr)

	var pool *pgxpool.Pool
	if dsn := strings.TrimSpace(os.Getenv("SOLOMAST_DATABASE_URL")); dsn != "" {
		var err error
		pool, err = pgdb.Open(ctx, dsn)
		if err != nil {
			return fmt.Errorf("connect panel database: %w", err)
		}
		defer pool.Close()
		logger.Info("connected to panel PostgreSQL 17")
	} else {
		logger.Warn("SOLOMAST_DATABASE_URL not set; starting panel without database connection")
	}

	var pinger httpapi.DatabasePinger
	if pool != nil {
		pinger = pool
	}

	handler := httpapi.NewServer(httpapi.Deps{
		Version: panelVersion,
		Logger:  logger,
		DB:      pinger,
		Clock:   clock.Real(),
		MCP:     mcp.NewGateway(),
		SSE:     httpapi.NewSSEBroker(),
	})

	httpSrv := &http.Server{
		Addr:              listenAddr,
		Handler:           handler,
		ReadHeaderTimeout: httpReadHeaderLimit,
	}

	bgWorker := worker.New()
	workerDone := make(chan error, 1)
	go func() {
		workerDone <- bgWorker.Start(ctx)
	}()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("solomast panel listening", "addr", listenAddr, "version", panelVersion)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		stop()
		if wErr := <-workerDone; wErr != nil && err == nil {
			return fmt.Errorf("background worker: %w", wErr)
		}
		return err
	case <-ctx.Done():
		logger.Info("shutting down solomast panel")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGracePeriod)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown http server: %w", err)
		}
		if wErr := <-workerDone; wErr != nil {
			return fmt.Errorf("background worker: %w", wErr)
		}
		return <-errCh
	}
}

func newLogger() *slog.Logger {
	level := slog.LevelInfo
	if strings.EqualFold(os.Getenv("SOLOMAST_LOG_LEVEL"), "debug") {
		level = slog.LevelDebug
	}
	opts := &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: redact.ReplaceAttr,
	}
	if strings.EqualFold(os.Getenv("SOLOMAST_LOG_FORMAT"), "text") {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
