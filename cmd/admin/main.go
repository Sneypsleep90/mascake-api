package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/mail"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Sneypsleep90/mascake-api/internal/adapters/outbound/postgres"
	"github.com/Sneypsleep90/mascake-api/internal/adapters/outbound/security"
	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/google/uuid"
)

func main() {
	if err := run(); err != nil {
		slog.Error("creating administrator failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	email := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || len(email) > 254 {
		return fmt.Errorf("ADMIN_EMAIL must be a valid email")
	}
	password := os.Getenv("ADMIN_PASSWORD")
	if utf8.RuneCountInString(password) < 8 || len(password) > 72 {
		return fmt.Errorf("ADMIN_PASSWORD must contain at least 8 characters and at most 72 bytes")
	}
	name := strings.TrimSpace(os.Getenv("ADMIN_NAME"))
	if name == "" {
		name = "Administrator"
	}
	phone := strings.TrimSpace(os.Getenv("ADMIN_PHONE"))
	if len(name) > 500 || (phone != "" && !shop.ValidPhone(phone)) {
		return domain.ErrInvalidInput
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := postgres.OpenPool(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	hash, err := security.NewBcryptPasswordHasher().Hash(password)
	if err != nil {
		return err
	}
	user, err := postgres.NewUserRepository(pool).Create(ctx, domain.User{
		ID: uuid.New(), Name: name, Email: email, Phone: phone,
		PasswordHash: hash, Role: domain.RoleAdmin, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	slog.Info("administrator created", "id", user.ID, "email", user.Email)
	return nil
}
