package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Aduragbemee/core-api/internal/auth"
	"github.com/Aduragbemee/core-api/internal/cache"
	"github.com/Aduragbemee/core-api/internal/config"
	"github.com/Aduragbemee/core-api/internal/database"
	"github.com/Aduragbemee/core-api/internal/handler"
	"github.com/Aduragbemee/core-api/internal/integrations/spotify"
	"github.com/Aduragbemee/core-api/internal/mailer"
	"github.com/Aduragbemee/core-api/internal/payments"
	"github.com/Aduragbemee/core-api/internal/repository"
	"github.com/Aduragbemee/core-api/internal/service"
	"github.com/Aduragbemee/core-api/internal/storage"
	"github.com/Aduragbemee/core-api/internal/worker"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	logger := newLogger(cfg)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 1. PostgreSQL
	pool, err := database.NewPool(ctx, cfg)
	if err != nil {
		logger.Error("failed to connect to PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := database.RunMigrations(ctx, pool, logger); err != nil {
		logger.Error("failed to run database migrations", "error", err)
		os.Exit(1)
	}

	// 2. Redis Cache
	redisClient := cache.New(cfg)
	defer func() { _ = redisClient.Close() }()
	if err := redisClient.Ping(ctx); err != nil {
		logger.Warn("redis unavailable at startup; continuing with degraded cache/rate-limit", "error", err)
	}

	// 3. S3 Object Storage
	s3Client, err := storage.NewS3Client(ctx, cfg)
	if err != nil {
		logger.Warn("s3 storage initialization failed; media presigning disabled", "error", err)
	}

	// 4. Repositories, Integrations, Services & Background Worker
	authRepo := repository.NewAuthRepository(pool)
	discogRepo := repository.NewDiscographyRepository(pool)
	merchRepo := repository.NewMerchRepository(pool)
	analyticsRepo := repository.NewAnalyticsRepository(pool)
	emailRepo := repository.NewEmailQueueRepository(pool)
	fanPortalRepo := repository.NewFanPortalRepository(pool)

	mailSender := mailer.NewSender(cfg.ResendAPIKey, cfg.EmailFromAddress, logger)
	paymentGW := payments.NewGateway(cfg.StripeSecretKey, cfg.PaystackSecretKey)
	spotifyClient := spotify.NewClient(cfg.SpotifyClientID, cfg.SpotifyClientSecret)

	tokenManager := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL, cfg.JWTIssuer)
	authService := service.NewAuthService(authRepo, tokenManager, logger)

	if err := authService.SeedInitialAdmin(ctx, cfg.SeedAdminEmail, cfg.SeedAdminPassword, cfg.SeedAdminName); err != nil {
		logger.Warn("failed to seed initial admin", "error", err)
	}

	scheduler := worker.NewScheduler(authRepo, merchRepo, analyticsRepo, emailRepo, mailSender, logger)
	go scheduler.Start(ctx)

	// 5. HTTP Router
	router := handler.NewRouter(handler.RouterDeps{
		Config:       cfg,
		Logger:       logger,
		DB:           pool,
		Cache:        redisClient,
		Tokens:       tokenManager,
		Auth:         handler.NewAuthHandler(authService),
		Discography:  handler.NewDiscographyHandler(discogRepo, redisClient, authService),
		Events:       handler.NewEventsHandler(repository.NewEventsRepository(pool)),
		Bookings:     handler.NewBookingsHandler(repository.NewBookingsRepository(pool), authService),
		FanClub:      handler.NewFanClubHandler(repository.NewFanClubRepository(pool)),
		Merch:        handler.NewMerchHandler(merchRepo, cfg.PaymentWebhookSecret),
		EPK:          handler.NewEPKHandler(repository.NewEPKRepository(pool), redisClient, s3Client),
		Analytics:    handler.NewAnalyticsHandler(analyticsRepo),
		FanPortal:    handler.NewFanPortalHandler(fanPortalRepo, authService, emailRepo),
		Integrations: handler.NewIntegrationsHandler(paymentGW, spotifyClient, cfg.SpotifyArtistID, discogRepo, emailRepo, authService),
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr(),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		logger.Info("starting HTTP server", "addr", cfg.HTTPAddr(), "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down gracefully...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("server stopped cleanly")
}

func newLogger(cfg *config.Config) *slog.Logger {
	var level slog.Level
	switch strings.ToLower(cfg.LogLevel) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{Level: level}
	if cfg.AppEnv == "production" {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}
