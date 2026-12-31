package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	DefaultAddr               = ":8080"
	DefaultDBPath             = "./data/coffeelog.db"
	DefaultBlobDir            = "./data/blobs"
	// DefaultAppName is the single backend default for the tentative app name
	// (override via COFFEELOG_APP_NAME; served to clients on /api/v1/health).
	DefaultAppName            = "Coffee Log"
	DefaultEnv                = "development"
	DefaultLogLevel           = "info"
	DefaultDevRPID            = "localhost"
	DefaultNominatimBaseURL   = "https://nominatim.openstreetmap.org"
	DefaultNominatimUserAgent = "CoffeeLog/0.1 (self-hosted coffee catalog)"
	DefaultGooglePlacesBaseURL = "https://places.googleapis.com"
	MinSecretLength           = 32
)

var defaultDevRPOrigins = []string{"http://localhost:5173", "http://localhost:8080"}

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Addr              string
	DBPath            string
	BlobDir           string
	AppName           string
	Env               string
	LogLevel          string
	TokenSecret       string
	CookieSecure      bool
	WebAuthnRPID        string
	WebAuthnRPOrigins   []string
	GooglePlacesAPIKey  string
	GooglePlacesBaseURL string
	NominatimBaseURL    string
	NominatimUserAgent  string
}

// PasskeysConfigured reports whether WebAuthn RP ID and origins are configured.
func (c Config) PasskeysConfigured() bool {
	return c.WebAuthnRPID != "" && len(c.WebAuthnRPOrigins) > 0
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
	rpID := envOrDefault(lookup, "COFFEELOG_WEBAUTHN_RP_ID", "")
	rpOrigins := parseCSVEnv(lookup, "COFFEELOG_WEBAUTHN_RP_ORIGINS")
	if env == "development" {
		if rpID == "" && len(rpOrigins) == 0 {
			rpID = DefaultDevRPID
			rpOrigins = append([]string(nil), defaultDevRPOrigins...)
		}
	}

	cfg := Config{
		Addr:              envOrDefault(lookup, "COFFEELOG_ADDR", DefaultAddr),
		DBPath:            envOrDefault(lookup, "COFFEELOG_DB_PATH", DefaultDBPath),
		BlobDir:           envOrDefault(lookup, "COFFEELOG_BLOB_DIR", DefaultBlobDir),
		AppName:           envOrDefault(lookup, "COFFEELOG_APP_NAME", DefaultAppName),
		Env:               env,
		LogLevel:          strings.ToLower(envOrDefault(lookup, "COFFEELOG_LOG_LEVEL", DefaultLogLevel)),
		TokenSecret:       envOrDefault(lookup, "COFFEELOG_TOKEN_SECRET", ""),
		CookieSecure:      cookieSecure,
		WebAuthnRPID:        rpID,
		WebAuthnRPOrigins:   rpOrigins,
		GooglePlacesAPIKey:  envOrDefault(lookup, "COFFEELOG_GOOGLE_PLACES_API_KEY", ""),
		GooglePlacesBaseURL: envOrDefault(lookup, "COFFEELOG_GOOGLE_PLACES_BASE_URL", DefaultGooglePlacesBaseURL),
		NominatimBaseURL:    envOrDefault(lookup, "COFFEELOG_NOMINATIM_BASE_URL", DefaultNominatimBaseURL),
		NominatimUserAgent:  envOrDefault(lookup, "COFFEELOG_NOMINATIM_USER_AGENT", DefaultNominatimUserAgent),
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func parseCSVEnv(lookup func(string) (string, bool), key string) []string {
	raw, ok := lookup(key)
	if !ok {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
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
	if (c.WebAuthnRPID != "") != (len(c.WebAuthnRPOrigins) > 0) {
		errs = append(errs, errors.New("COFFEELOG_WEBAUTHN_RP_ID and COFFEELOG_WEBAUTHN_RP_ORIGINS must both be set when configuring passkeys"))
	}
	for _, origin := range c.WebAuthnRPOrigins {
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, fmt.Errorf("invalid COFFEELOG_WEBAUTHN_RP_ORIGINS entry %q (must be an http:// or https:// origin)", origin))
		}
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
