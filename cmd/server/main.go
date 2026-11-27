package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"sim-tcb/internal/auth"
	"sim-tcb/internal/config"
	"sim-tcb/internal/db"
	"sim-tcb/internal/handler"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	seedFlag := flag.Bool("seed", false, "Populate sample electrical categories, suppliers, and items idempotently")
	resetPasswordFlag := flag.String("reset-password", "", "Reset the owner account password and exit")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("configuration error", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database pool initialization failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := waitForDB(ctx, pool, 15*time.Second); err != nil {
		slog.Error("database unreachable", "error", err)
		os.Exit(1)
	}

	if err := db.RunMigrations(ctx, pool); err != nil {
		slog.Error("database migration failed", "error", err)
		os.Exit(1)
	}

	if err := db.EnsureOwnerAccount(ctx, pool, cfg.InitialOwnerPassword); err != nil {
		slog.Error("owner account bootstrap failed", "error", err)
		os.Exit(1)
	}

	if *resetPasswordFlag != "" {
		if err := db.ResetOwnerPassword(ctx, pool, *resetPasswordFlag); err != nil {
			slog.Error("password reset failed", "error", err)
			os.Exit(1)
		}
		slog.Info("owner password updated successfully")
		return
	}

	if *seedFlag {
		seeded, err := db.SeedSampleData(ctx, pool)
		if err != nil {
			slog.Error("sample data seed failed", "error", err)
			os.Exit(1)
		}
		if seeded {
			slog.Info("sample electrical data seeded successfully")
		} else {
			slog.Info("sample data already exists; seed skipped")
		}
		return
	}

	sessions := auth.NewSessionManager(pool, cfg.SessionIdleTimeout, cfg.SessionLifetime, cfg.CookieSecure)
	router := handler.NewRouter(cfg, pool, sessions)

	srv := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("server starting", "port", cfg.AppPort, "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		slog.Error("server error", "error", err)
		os.Exit(1)
	case sig := <-stop:
		slog.Info("shutdown signal received", "signal", sig.String())
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	slog.Info("server stopped cleanly")
}

func waitForDB(ctx context.Context, pool *pgxpool.Pool, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err := pool.Ping(pingCtx)
		cancel()
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return err
		}
		time.Sleep(500 * time.Millisecond)
	}
}
