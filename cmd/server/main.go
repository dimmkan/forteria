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

	"forteria.dev/forteria/internal/auth"
	"forteria.dev/forteria/internal/config"
	"forteria.dev/forteria/internal/database"
	"forteria.dev/forteria/internal/gitaly"
	"forteria.dev/forteria/internal/githttp"
	"forteria.dev/forteria/internal/groups"
	"forteria.dev/forteria/internal/httpapi"
	"forteria.dev/forteria/internal/internalapi"
	"forteria.dev/forteria/internal/observability"
	"forteria.dev/forteria/internal/permissions"
	"forteria.dev/forteria/internal/projects"
	"forteria.dev/forteria/internal/repositories"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if len(os.Args) == 2 && os.Args[1] == "--validate-config" {
		if _, err := config.Load(); err != nil {
			logger.Error("configuration validation failed", "error", err.Error())
			os.Exit(1)
		}
		return
	}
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

	gitalyClient, err := gitaly.Dial(cfg.GitalySocket, cfg.GitalyTokenFile)
	if err != nil {
		return errors.New("gitaly client initialization failed")
	}
	defer gitalyClient.Close()
	verifier, err := internalapi.NewVerifier(cfg.WorkhorseSecretFile, cfg.ShellSecretFile)
	if err != nil {
		return errors.New("service authentication initialization failed")
	}
	store := projects.NewStore(db.DB)
	groupStore := groups.NewStore(db.DB)
	tokenService := auth.NewTokenService(db.DB)
	userService := auth.NewService(db.DB)
	sessionService := auth.NewSessionService(db.DB, cfg.SessionTTL)
	authenticator := httpapi.NewAuthenticator(tokenService, sessionService)
	permissionService := permissions.NewService(db.DB, store)
	lifecycle := repositories.NewLifecycle(db.DB, gitalyClient, logger)
	repositoryReader := repositories.NewReader(gitalyClient)
	workhorseChecker := githttp.NewWorkhorseChecker(cfg.WorkhorseHealthSock)
	healthHandler := httpapi.NewHealthHandler(
		httpapi.Dependency{Name: "postgresql", Check: func(ctx context.Context) error {
			checkCtx, cancel := context.WithTimeout(ctx, cfg.DependencyTimeout)
			defer cancel()
			return db.Check(checkCtx)
		}},
		httpapi.Dependency{Name: "gitaly", Check: func(ctx context.Context) error {
			checkCtx, cancel := context.WithTimeout(ctx, cfg.DependencyTimeout)
			defer cancel()
			return gitalyClient.Check(checkCtx)
		}},
		httpapi.Dependency{Name: "workhorse", Check: func(ctx context.Context) error {
			checkCtx, cancel := context.WithTimeout(ctx, cfg.DependencyTimeout)
			defer cancel()
			return workhorseChecker.Check(checkCtx)
		}},
	)
	router := httpapi.NewRouter(
		healthHandler,
		httpapi.NewBrowserHandler(userService, sessionService, authenticator, groupStore, store, permissionService, repositoryReader, lifecycle, cfg.SignupEnabled, cfg.SecureCookies, cfg.ExternalURL, logger),
		httpapi.NewRepositoryHandler(store, authenticator, permissionService, repositoryReader),
		internalapi.NewHandler(store, permissionService, verifier),
		githttp.NewAuthorizationHandler(store, tokenService, permissionService, gitalyClient, verifier),
	)
	reconcileCtx, stopReconcile := context.WithCancel(context.Background())
	defer stopReconcile()
	go reconcileLoop(reconcileCtx, logger, lifecycle, cfg.ReconcileInterval)
	go sessionCleanupLoop(reconcileCtx, logger, sessionService)
	server := &http.Server{
		Addr:              cfg.HTTPAddress,
		Handler:           observability.Middleware(logger, router),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	server.RegisterOnShutdown(stopReconcile)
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

func sessionCleanupLoop(ctx context.Context, logger *slog.Logger, sessions *auth.SessionService) {
	for {
		cleanupCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := sessions.CleanupExpired(cleanupCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Error("browser session cleanup incomplete", "error", err.Error())
		}
		timer := time.NewTimer(time.Hour)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func reconcileLoop(ctx context.Context, logger *slog.Logger, lifecycle *repositories.Lifecycle, interval time.Duration) {
	for {
		reconcileCtx, cancel := context.WithTimeout(ctx, time.Minute)
		err := lifecycle.Reconcile(reconcileCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Error("repository reconciliation incomplete", "error", err.Error())
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
