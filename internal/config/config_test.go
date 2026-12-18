package config

import (
	"log/slog"
	"strings"
	"testing"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"DB_DSN":  "app:app@tcp(localhost:3306)/order_api",
		"API_KEY": "0123456789abcdef",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env != "production" || cfg.HTTPAddr != ":8080" || cfg.TaxPercent != 10 ||
		cfg.AutoMigrate || cfg.LogLevel != slog.LevelInfo {
		t.Errorf("got %+v", cfg)
	}
}

func TestLoadReportsEveryProblem(t *testing.T) {
	_, err := Load(env(map[string]string{
		"APP_ENV":      "staging",
		"API_KEY":      "short",
		"TAX_PERCENT":  "120",
		"AUTO_MIGRATE": "maybe",
		"LOG_LEVEL":    "loud",
	}))
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{"APP_ENV", "DB_DSN", "API_KEY", "TAX_PERCENT", "AUTO_MIGRATE", "LOG_LEVEL"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s:\n%v", want, err)
		}
	}
}
