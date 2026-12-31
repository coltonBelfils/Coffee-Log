package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"coffeelog/internal/auth"
	"coffeelog/internal/config"
	"coffeelog/internal/httpapi"
	"coffeelog/internal/media"
	"coffeelog/internal/places"
	"coffeelog/internal/service"
	"coffeelog/internal/store/sqlite"
	"coffeelog/migrations"
	webassets "coffeelog/web"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "coffeelog: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger, err := newLogger(cfg)
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}

	db, err := sqlite.Open(ctx, cfg.DBPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			logger.Error("close database failed", "error", closeErr)
		}
	}()

	applied, err := sqlite.Migrate(ctx, db, migrations.FS)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	logger.Info("database migrations complete", "applied", applied)

	tokenSecret := []byte(cfg.TokenSecret)
	if len(tokenSecret) == 0 {
		tokenSecret = make([]byte, 32)
		if _, err := rand.Read(tokenSecret); err != nil {
			return fmt.Errorf("generate ephemeral token secret: %w", err)
		}
		logger.Warn("COFFEELOG_TOKEN_SECRET is unset; using ephemeral development secret")
	}

	authStore := sqlite.NewAuthStore(db)
	authSvc, err := auth.NewService(auth.Options{
		Store:       authStore,
		TokenSecret: tokenSecret,
	})
	if err != nil {
		return fmt.Errorf("init auth service: %w", err)
	}

	var passkeySvc *auth.PasskeyService
	if cfg.PasskeysConfigured() {
		passkeySvc, err = auth.NewPasskeyService(auth.PasskeyOptions{
			RPDisplayName: cfg.AppName,
			RPID:          cfg.WebAuthnRPID,
			RPOrigins:     cfg.WebAuthnRPOrigins,
			PasskeyStore:  sqlite.NewPasskeyStore(db),
			AuthStore:     authStore,
			AuthService:   authSvc,
		})
		if err != nil {
			return fmt.Errorf("init passkey service: %w", err)
		}
		logger.Info("webauthn passkeys enabled", "rp_id", cfg.WebAuthnRPID)
	} else {
		logger.Info("webauthn passkeys disabled (set COFFEELOG_WEBAUTHN_RP_ID and COFFEELOG_WEBAUTHN_RP_ORIGINS to enable)")
	}

	blobs, err := media.NewLocalBlobStore(cfg.BlobDir)
	if err != nil {
		return fmt.Errorf("init blob store: %w", err)
	}

	webFS, err := webassets.DistFS()
	if err != nil {
		return fmt.Errorf("load embedded web assets: %w", err)
	}

	placeRegistry := places.NewRegistry(
		places.ProviderNominatim,
		places.NewNominatimProvider(places.NominatimOptions{
			BaseURL:   cfg.NominatimBaseURL,
			UserAgent: cfg.NominatimUserAgent,
		}),
	)
	if cfg.GooglePlacesAPIKey != "" {
		placeRegistry.Register(places.NewGooglePlacesProvider(places.GooglePlacesOptions{
			APIKey:  cfg.GooglePlacesAPIKey,
			BaseURL: cfg.GooglePlacesBaseURL,
		}))
		logger.Info("google places provider enabled")
	} else {
		logger.Info("google places provider disabled (set COFFEELOG_GOOGLE_PLACES_API_KEY to enable)")
	}

	router := httpapi.NewRouter(httpapi.Dependencies{
		AppName:      cfg.AppName,
		DB:           db,
		Auth:         authSvc,
		Passkeys:     passkeySvc,
		Shops:        service.NewShopService(sqlite.NewShopStore(db), nil),
		Catalog:      service.NewCatalogService(sqlite.NewCatalogStore(db), nil),
		Menu:         sqlite.NewMenuStore(db),
		Reviews:      sqlite.NewReviewStore(db),
		Visits:       sqlite.NewVisitStore(db),
		Notes:        sqlite.NewNoteStore(db),
		Lists:        sqlite.NewListStore(db),
		Revisions:    sqlite.NewRevisionStore(db),
		Search:       sqlite.NewSearchStore(db),
		Places:       placeRegistry,
		Photos:       sqlite.NewPhotoStore(db),
		Blobs:        blobs,
		WebAssets:    webFS,
		CookieSecure: cfg.CookieSecure,
		Logger:       logger,
	})

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server listening", "addr", cfg.Addr, "env", cfg.Env, "app_name", cfg.AppName)
		if serveErr := srv.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
		close(errCh)
	}()

	select {
	case serveErr := <-errCh:
		if serveErr != nil {
			return fmt.Errorf("http server: %w", serveErr)
		}
		return nil
	case <-ctx.Done():
		logger.Info("shutting down server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
		return <-errCh
	}
}

func newLogger(cfg config.Config) (*slog.Logger, error) {
	level, err := config.ParseLogLevel(cfg.LogLevel)
	if err != nil {
		return nil, err
	}
	opts := &slog.HandlerOptions{Level: level}
	if cfg.Env == "production" {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts)), nil
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts)), nil
}
