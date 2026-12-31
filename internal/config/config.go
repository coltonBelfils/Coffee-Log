package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

const (
	DefaultAddr     = ":8080"
	DefaultDBPath   = "./data/coffeelog.db"
	DefaultBlobDir  = "./data/blobs"
	DefaultAppName  = "Coffee Log"
	DefaultEnv      = "development"
	DefaultLogLevel = "info"
	MinSecretLength = 32
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Addr         string
	DBPath       string
	BlobDir      string
	AppName      string
	Env          string
	LogLevel     string
	TokenSecret  string
	CookieSecure bool
}

// Load reads configuration from COFFEELOG_* environment variables and validates it.
func Load() (Config, error) {
	return loadFrom(os.LookupEnv)
}

func loadFrom(lookup func(string) (string, bool)) (Config, error) {
	env := strings.ToLower(envOrDefault(lookup, "COFFEELOG_ENV", DefaultEnv))
	cookieSecure := env == "production"
	if raw, ok := lookup("COFFEELOG_COOKIE_SECURE"); ok && strings.TrimSpace(raw) != "" {
		parsed, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			return Config{}, fmt.Errorf("invalid COFFEELOG_COOKIE_SECURE %q: %w", raw, err)
		}
		cookieSecure = parsed
	}
	cfg := Config{
		Addr:         envOrDefault(lookup, "COFFEELOG_ADDR", DefaultAddr),
		DBPath:       envOrDefault(lookup, "COFFEELOG_DB_PATH", DefaultDBPath),
		BlobDir:      envOrDefault(lookup, "COFFEELOG_BLOB_DIR", DefaultBlobDir),
		AppName:      envOrDefault(lookup, "COFFEELOG_APP_NAME", DefaultAppName),
		Env:          env,
		LogLevel:     strings.ToLower(envOrDefault(lookup, "COFFEELOG_LOG_LEVEL", DefaultLogLevel)),
		TokenSecret:  envOrDefault(lookup, "COFFEELOG_TOKEN_SECRET", ""),
		CookieSecure: cookieSecure,
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func envOrDefault(lookup func(string) (string, bool), key, fallback string) string {
	val, ok := lookup(key)
	if !ok {
		return fallback
	}
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return fallback
	}
	return trimmed
}

// Validate checks that all configuration values are present and recognized.
func (c Config) Validate() error {
	var errs []error
	if strings.TrimSpace(c.Addr) == "" {
		errs = append(errs, errors.New("COFFEELOG_ADDR must not be empty"))
	}
	if strings.TrimSpace(c.DBPath) == "" {
		errs = append(errs, errors.New("COFFEELOG_DB_PATH must not be empty"))
	}
	if strings.TrimSpace(c.BlobDir) == "" {
		errs = append(errs, errors.New("COFFEELOG_BLOB_DIR must not be empty"))
	}
	if strings.TrimSpace(c.AppName) == "" {
		errs = append(errs, errors.New("COFFEELOG_APP_NAME must not be empty"))
	}
	switch c.Env {
	case "development", "production":
	default:
		errs = append(errs, fmt.Errorf("invalid COFFEELOG_ENV %q (must be development or production)", c.Env))
	}
	if c.Env == "production" && len(c.TokenSecret) < MinSecretLength {
		errs = append(errs, fmt.Errorf("COFFEELOG_TOKEN_SECRET must be at least %d characters in production", MinSecretLength))
	}
	if c.TokenSecret != "" && len(c.TokenSecret) < MinSecretLength {
		errs = append(errs, fmt.Errorf("COFFEELOG_TOKEN_SECRET must be at least %d characters when set", MinSecretLength))
	}
	if _, err := ParseLogLevel(c.LogLevel); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// ParseLogLevel converts a configured level name into slog.Level.
func ParseLogLevel(level string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("invalid COFFEELOG_LOG_LEVEL %q (must be debug, info, warn, or error)", level)
	}
}
