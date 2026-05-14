// Command server is the AI Gateway HTTP server entrypoint.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ai-gateway/backend/internal/config"
	"github.com/ai-gateway/backend/internal/crypto"
	"github.com/ai-gateway/backend/internal/db"
	"github.com/ai-gateway/backend/internal/logger"
	"github.com/ai-gateway/backend/internal/providers"
	"github.com/ai-gateway/backend/internal/redisclient"
	"github.com/ai-gateway/backend/internal/server"
	"github.com/ai-gateway/backend/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		// We don't have a logger yet; print and exit.
		println("config load failed:", err.Error())
		os.Exit(1)
	}

	lg := logger.New(cfg.LogLevel)

	// Validate master key on boot so we fail fast in misconfigured environments.
	if _, err := crypto.LoadMasterKey(cfg.MasterKey); err != nil {
		lg.Error("invalid master key", "error", err)
		os.Exit(1)
	}

	rootCtx, cancelRoot := context.WithCancel(context.Background())
	defer cancelRoot()

	pool, err := db.Connect(rootCtx, cfg.DatabaseURL)
	if err != nil {
		lg.Error("connect postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	lg.Info("postgres connected")

	if err := db.Migrate(rootCtx, pool); err != nil {
		lg.Error("run migrations", "error", err)
		os.Exit(1)
	}
	lg.Info("migrations applied")

	if err := providers.Seed(rootCtx, lg, store.New(pool), cfg); err != nil {
		lg.Error("seed providers", "error", err)
		os.Exit(1)
	}
	lg.Info("providers seeded")

	rdb, err := redisclient.New(rootCtx, cfg.RedisURL)
	if err != nil {
		lg.Error("connect redis", "error", err)
		os.Exit(1)
	}
	defer func() { _ = rdb.Close() }()
	lg.Info("redis connected")

	mux := server.New(&server.Deps{
		Cfg:    cfg,
		Logger: lg,
		DB:     pool,
		Redis:  rdb,
	})

	addr := ":" + cfg.AppPort
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		// Long timeouts to permit SSE streams; per-handler context handles cancellation.
		ReadTimeout:  0,
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}

	// Graceful shutdown.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		lg.Info("shutdown signal received")
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			lg.Error("server shutdown", "error", err)
		}
		cancelRoot()
	}()

	lg.Info("server listening", "addr", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		lg.Error("listen and serve", "error", err)
		os.Exit(1)
	}
	lg.Info("server stopped")
}
