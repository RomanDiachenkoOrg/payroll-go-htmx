// Command server runs the payroll web application.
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

	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/auth"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/config"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/db"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/handlers"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/seed"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/internal/store"
	"github.com/RomanDiachenkoOrg/payroll-go-htmx/web"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg := config.FromEnv()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	conn, err := db.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := db.Migrate(ctx, conn); err != nil {
		return err
	}
	st := store.New(conn)
	if !cfg.SkipSeed {
		seeded, err := seed.Run(ctx, st)
		if err != nil {
			return err
		}
		if seeded {
			logger.Info("loaded demo data", "password", seed.DemoPassword)
		}
	}

	if cfg.SessionKey == "" {
		logger.Warn("SESSION_KEY is not set; using a random key, sessions will not survive restarts")
	}
	app, err := handlers.New(handlers.Options{
		Store:    st,
		Sessions: auth.NewManager(cfg.SessionKey, 12*time.Hour, cfg.SecureCookies),
		Logger:   logger,
		Assets:   web.FS,
	})
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           app.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", "http://localhost:"+cfg.Port, "db", cfg.DBPath)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}
