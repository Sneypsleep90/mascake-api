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

	httpadapter "github.com/Sneypsleep90/mascake-api/internal/adapters/inbound/http"
	"github.com/Sneypsleep90/mascake-api/internal/adapters/outbound/postgres"
	"github.com/Sneypsleep90/mascake-api/internal/adapters/outbound/security"
	"github.com/Sneypsleep90/mascake-api/internal/application/auth"
	"github.com/Sneypsleep90/mascake-api/internal/application/cakes"
	"github.com/Sneypsleep90/mascake-api/internal/application/orders"
	"github.com/Sneypsleep90/mascake-api/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("loading configuration", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parseLogLevel(cfg.LogLevel)}))
	if err := run(cfg, logger); err != nil {
		logger.Error("server stopped with an error", "error", err)
		os.Exit(1)
	}
}

func run(cfg config.Config, logger *slog.Logger) error {
	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelStartup()
	pool, err := postgres.OpenPool(startupCtx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	tokens, err := security.NewJWTTokenService(cfg.JWTSecret, cfg.JWTAccessTTL)
	if err != nil {
		return err
	}
	users := postgres.NewUserRepository(pool)
	cakeRepository := postgres.NewCakeRepository(pool)
	orderRepository := postgres.NewOrderRepository(pool)
	passwordHasher := security.NewBcryptPasswordHasher()
	authUseCase := auth.NewService(users, passwordHasher, tokens)
	cakeUseCase := cakes.NewService(cakeRepository, users)
	orderUseCase := orders.NewService(orderRepository, cakeRepository, users)
	router := httpadapter.NewRouter(logger, authUseCase, cakeUseCase, orderUseCase, tokens)

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("HTTP server listening", "address", cfg.HTTPAddr)
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-serverCtx.Done():
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelShutdown()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return err
		}
		if err := <-serverErrors; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		logger.Info("HTTP server shut down")
		return nil
	}
}

func parseLogLevel(value string) slog.Level {
	switch strings.ToLower(value) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
