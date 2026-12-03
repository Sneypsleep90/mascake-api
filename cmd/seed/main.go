package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/adapters/outbound/postgres"
	"github.com/Sneypsleep90/mascake-api/internal/bootstrap"
)

func main() {
	if err := run(); err != nil {
		slog.Error("seeding catalog failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := postgres.OpenPool(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	cakes, err := bootstrap.Catalog()
	if err != nil {
		return err
	}
	uploadsDir := os.Getenv("UPLOADS_DIR")
	if uploadsDir == "" {
		uploadsDir = "./uploads"
	}
	imagesWritten, err := bootstrap.WriteCatalogImages(uploadsDir)
	if err != nil {
		return err
	}
	count, err := postgres.NewShopRepository(pool).SeedCakes(ctx, cakes)
	if err != nil {
		return err
	}
	slog.Info("catalog seeded", "inserted", count, "imagesWritten", imagesWritten)
	return nil
}
