package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppPort              string
	AppEnv               string
	DatabaseURL          string
	InitialOwnerPassword string
	SessionIdleTimeout   time.Duration
	SessionLifetime      time.Duration
	CookieSecure         bool
	TrustProxy           bool
}

func Load() (Config, error) {
	cfg := Config{
		AppPort:              getEnv("APP_PORT", "8080"),
		AppEnv:               getEnv("APP_ENV", "production"),
		DatabaseURL:          strings.TrimSpace(os.Getenv("DATABASE_URL")),
		InitialOwnerPassword: os.Getenv("INITIAL_OWNER_PASSWORD"),
		SessionIdleTimeout:   time.Duration(getEnvInt("SESSION_IDLE_HOURS", 12)) * time.Hour,
		SessionLifetime:      time.Duration(getEnvInt("SESSION_LIFETIME_HOURS", 24)) * time.Hour,
		CookieSecure:         getEnvBool("COOKIE_SECURE", true),
		TrustProxy:           getEnvBool("TRUST_PROXY", true),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.SessionIdleTimeout <= 0 {
		cfg.SessionIdleTimeout = 12 * time.Hour
	}
	if cfg.SessionLifetime <= 0 {
		cfg.SessionLifetime = 24 * time.Hour
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return parsed
}
