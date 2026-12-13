package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"forteria.dev/forteria/internal/config"
	"forteria.dev/forteria/internal/database"
	"forteria.dev/forteria/internal/gitaly"
	"forteria.dev/forteria/internal/githttp"
	"forteria.dev/forteria/internal/httpapi"
	"forteria.dev/forteria/internal/observability"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err.Error())
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	startupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.Open(startupCtx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("database connection failed")
	}
	defer db.Close()

	gitalyChecker := gitaly.NewChecker(cfg.GitalySocket, cfg.GitalyTokenFile)
	workhorseChecker := githttp.NewWorkhorseChecker(cfg.WorkhorseHealthSock)
	handler := httpapi.NewHealthHandler(
		httpapi.Dependency{Name: "postgresql", Check: func(ctx context.Context) error {
			checkCtx, cancel := context.WithTimeout(ctx, cfg.DependencyTimeout)
			defer cancel()
			return db.Check(checkCtx)
		}},
		httpapi.Dependency{Name: "gitaly", Check: func(ctx context.Context) error {
			checkCtx, cancel := context.WithTimeout(ctx, cfg.DependencyTimeout)
			defer cancel()
			return gitalyChecker.Check(checkCtx)
		}},
		httpapi.Dependency{Name: "workhorse", Check: func(ctx context.Context) error {
			checkCtx, cancel := context.WithTimeout(ctx, cfg.DependencyTimeout)
			defer cancel()
			return workhorseChecker.Check(checkCtx)
		}},
	)
	server := &http.Server{
		Addr:              cfg.HTTPAddress,
		Handler:           observability.Middleware(logger, handler),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	server.RegisterOnShutdown(func() {
		logger.Info("server draining")
	})
	serveErrors := make(chan error, 1)
	go func() {
		logger.Info("server listening", "address", cfg.HTTPAddress)
		serveErrors <- server.ListenAndServe()
	}()

	signals, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	select {
	case err := <-serveErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-signals.Done():
		logger.Info("shutdown started")
		ctx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		return server.Shutdown(ctx)
	}
}
