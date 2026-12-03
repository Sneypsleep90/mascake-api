package config

import (
	"errors"
	"os"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr     string
	DatabaseURL  string
	JWTSecret    string
	JWTAccessTTL time.Duration
	LogLevel     string
	UploadsDir   string
}

func Load() (Config, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if len(jwtSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET must contain at least 32 bytes")
	}

	logLevel := strings.ToLower(envOr("LOG_LEVEL", "info"))
	switch logLevel {
	case "debug", "info", "warn", "warning", "error":
	default:
		return Config{}, errors.New("LOG_LEVEL must be debug, info, warn, or error")
	}

	ttl := 15 * time.Minute
	if value := os.Getenv("JWT_ACCESS_TTL"); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed <= 0 {
			return Config{}, errors.New("JWT_ACCESS_TTL must be a positive duration, for example 15m")
		}
		ttl = parsed
	}

	return Config{
		HTTPAddr:     envOr("HTTP_ADDR", ":8080"),
		DatabaseURL:  databaseURL,
		JWTSecret:    jwtSecret,
		JWTAccessTTL: ttl,
		LogLevel:     logLevel,
		UploadsDir:   envOr("UPLOADS_DIR", "./uploads"),
	}, nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
