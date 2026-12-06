// Command api serves the FactIQ HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"factiq/internal/auth"
	"factiq/internal/config"
	"factiq/internal/httpapi"
	"factiq/internal/repository/memory"
	"factiq/internal/repository/postgres"
	"factiq/internal/service"

	"github.com/jackc/pgx/v5/pgxpool"
)

const shutdownTimeout = 10 * time.Second

var errDemoDataInProduction = errors.New(
	"refusing to start in production: the only data store is in-memory demo data, " +
		"including accounts with a public password (set ALLOW_DEMO_DATA=true to override)")

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if path, err := config.LoadDotEnv(); err != nil {
		logger.Error("read .env", "error", err)
		os.Exit(1)
	} else if path != "" {
		logger.Info("loaded .env (development only)", "path", path)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

// run serves until ctx is cancelled, then shuts down gracefully.
func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	data := dataStore(memory.NewStore())
	if cfg.DataStore == config.DataStorePostgres {
		pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
		if err != nil {
			return errors.New("open database pool: check DATABASE_URL")
		}
		defer pool.Close()
		if err := pool.Ping(ctx); err != nil {
			// The error can echo the connection string, so it is not wrapped.
			return errors.New("database not reachable: check DATABASE_URL, user, password and host")
		}
		data = postgres.New(pool, config.TargetMachines())
		logger.Info("serving dashboard data from PostgreSQL")
	}

	handler, err := newHandlerWith(cfg, logger, data)
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:              net.JoinHostPort("", cfg.Port),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("FactIQ API listening", "addr", server.Addr, "env", cfg.Env)
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

// dataStore is everything the dashboard reads; the demo store and the
// PostgreSQL store both provide it.
type dataStore interface {
	service.MachineRepository
	service.OperatorRepository
	service.QualityRepository
	service.AdminRepository
}

// newHandler serves the demo data.
func newHandler(cfg config.Config, logger *slog.Logger) (http.Handler, error) {
	return newHandlerWith(cfg, logger, memory.NewStore())
}

// newHandlerWith is the composition root: it wires storage, use cases and
// transport. Accounts always come from the demo store.
func newHandlerWith(cfg config.Config, logger *slog.Logger, data dataStore) (http.Handler, error) {
	// The only data store so far holds demo data and accounts whose password is
	// public, so production must opt in explicitly.
	if cfg.IsProduction() {
		if !cfg.AllowDemoData {
			return nil, errDemoDataInProduction
		}
		logger.Warn("running in production with in-memory demo data and public demo accounts")
	}
	if len(cfg.TrustedProxies) > 0 {
		logger.Info("trusting X-Forwarded-For from proxies", "proxies", cfg.TrustedProxies)
	}
	accounts := memory.NewStore()
	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.TokenTTL)

	machines := service.NewMachines(data)
	operators := service.NewOperators(data)
	quality := service.NewQuality(data)

	return httpapi.NewRouter(httpapi.Options{
		Services: httpapi.Services{
			Auth:      service.NewAuth(accounts, tokens),
			Overview:  service.NewOverview(data, machines, operators, quality),
			Machines:  machines,
			Operators: operators,
			Quality:   quality,
			Reports:   service.NewReports(data, operators, quality),
			Admin:     service.NewAdmin(data, data),
		},
		Tokens: tokens,
		// Production is served over HTTPS; development runs on plain HTTP.
		Session:        httpapi.SessionCookie{Secure: cfg.IsProduction(), TTL: cfg.TokenTTL},
		AllowedOrigins: cfg.AllowedOrigins,
		TrustedProxies: cfg.TrustedProxies,
		Logger:         logger,
	})
}
