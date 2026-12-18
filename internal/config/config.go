// Package config reads the service settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
)

type Config struct {
	// Env is "development" or "production". Development turns on Gin's debug output.
	Env      string
	HTTPAddr string
	DBDSN    string
	// APIKey protects every endpoint that changes data or shows customer data.
	APIKey     string
	TaxPercent int
	// AutoMigrate applies pending database migrations when the service starts.
	AutoMigrate bool
	LogLevel    slog.Level
}

const minAPIKeyLen = 16

// Load reads the configuration through getenv, which is os.Getenv outside tests.
// It reports every problem at once.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Env:        valueOr(getenv("APP_ENV"), "production"),
		HTTPAddr:   valueOr(getenv("HTTP_ADDR"), ":8080"),
		DBDSN:      getenv("DB_DSN"),
		APIKey:     getenv("API_KEY"),
		TaxPercent: 10,
	}
	var errs []error

	if cfg.Env != "development" && cfg.Env != "production" {
		errs = append(errs, fmt.Errorf("APP_ENV must be development or production, got %q", cfg.Env))
	}
	if cfg.DBDSN == "" {
		errs = append(errs, errors.New("DB_DSN is required"))
	}
	if len(cfg.APIKey) < minAPIKeyLen {
		errs = append(errs, fmt.Errorf("API_KEY is required and must be at least %d characters", minAPIKeyLen))
	}
	if s := getenv("TAX_PERCENT"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > 100 {
			errs = append(errs, fmt.Errorf("TAX_PERCENT must be a whole number from 0 to 100, got %q", s))
		} else {
			cfg.TaxPercent = n
		}
	}
	if s := getenv("AUTO_MIGRATE"); s != "" {
		b, err := strconv.ParseBool(s)
		if err != nil {
			errs = append(errs, fmt.Errorf("AUTO_MIGRATE must be true or false, got %q", s))
		}
		cfg.AutoMigrate = b
	}
	if s := getenv("LOG_LEVEL"); s != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(strings.ToUpper(s))); err != nil {
			errs = append(errs, fmt.Errorf("LOG_LEVEL must be debug, info, warn or error, got %q", s))
		}
	}

	return cfg, errors.Join(errs...)
}

func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
