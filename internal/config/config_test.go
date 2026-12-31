package config

import (
	"log/slog"
	"strings"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := loadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatalf("loadFrom defaults failed: %v", err)
	}
	if cfg.Addr != DefaultAddr {
		t.Errorf("Addr = %q, want %q", cfg.Addr, DefaultAddr)
	}
	if cfg.DBPath != DefaultDBPath {
		t.Errorf("DBPath = %q, want %q", cfg.DBPath, DefaultDBPath)
	}
	if cfg.BlobDir != DefaultBlobDir {
		t.Errorf("BlobDir = %q, want %q", cfg.BlobDir, DefaultBlobDir)
	}
	if cfg.AppName != DefaultAppName {
		t.Errorf("AppName = %q, want %q", cfg.AppName, DefaultAppName)
	}
	if cfg.Env != DefaultEnv {
		t.Errorf("Env = %q, want %q", cfg.Env, DefaultEnv)
	}
	if cfg.LogLevel != DefaultLogLevel {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, DefaultLogLevel)
	}
	if cfg.WebAuthnRPID != DefaultDevRPID || len(cfg.WebAuthnRPOrigins) != 2 || !cfg.PasskeysConfigured() {
		t.Errorf("expected dev WebAuthn defaults, got rpID=%q origins=%v", cfg.WebAuthnRPID, cfg.WebAuthnRPOrigins)
	}
	if cfg.GooglePlacesAPIKey != "" {
		t.Errorf("GooglePlacesAPIKey = %q, want empty default", cfg.GooglePlacesAPIKey)
	}
	if cfg.GooglePlacesBaseURL != DefaultGooglePlacesBaseURL {
		t.Errorf("GooglePlacesBaseURL = %q, want %q", cfg.GooglePlacesBaseURL, DefaultGooglePlacesBaseURL)
	}
	if cfg.NominatimBaseURL != DefaultNominatimBaseURL {
		t.Errorf("NominatimBaseURL = %q, want %q", cfg.NominatimBaseURL, DefaultNominatimBaseURL)
	}
	if cfg.NominatimUserAgent != DefaultNominatimUserAgent {
		t.Errorf("NominatimUserAgent = %q, want %q", cfg.NominatimUserAgent, DefaultNominatimUserAgent)
	}
}

func TestPlaceLookupConfigOverrides(t *testing.T) {
	env := map[string]string{
		"COFFEELOG_GOOGLE_PLACES_API_KEY":  "test-google-key",
		"COFFEELOG_GOOGLE_PLACES_BASE_URL": "https://places.example.test",
		"COFFEELOG_NOMINATIM_BASE_URL":     "https://nominatim.example.test",
		"COFFEELOG_NOMINATIM_USER_AGENT":   "CoffeeLogTest/1.0",
	}
	cfg, err := loadFrom(func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	})
	if err != nil {
		t.Fatalf("loadFrom failed: %v", err)
	}
	if cfg.GooglePlacesAPIKey != "test-google-key" ||
		cfg.GooglePlacesBaseURL != "https://places.example.test" ||
		cfg.NominatimBaseURL != "https://nominatim.example.test" ||
		cfg.NominatimUserAgent != "CoffeeLogTest/1.0" {
		t.Fatalf("unexpected place lookup config: %+v", cfg)
	}
}

func TestWebAuthnConfigValidation(t *testing.T) {
	// Production defaults to passkeys disabled unless explicitly configured.
	cfg, err := loadFrom(func(k string) (string, bool) {
		switch k {
		case "COFFEELOG_ENV":
			return "production", true
		case "COFFEELOG_TOKEN_SECRET":
			return "0123456789abcdef0123456789abcdef", true
		}
		return "", false
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.PasskeysConfigured() {
		t.Errorf("expected passkeys disabled in production without explicit RP config")
	}

	// Valid production WebAuthn config.
	cfg, err = loadFrom(func(k string) (string, bool) {
		switch k {
		case "COFFEELOG_ENV":
			return "production", true
		case "COFFEELOG_TOKEN_SECRET":
			return "0123456789abcdef0123456789abcdef", true
		case "COFFEELOG_WEBAUTHN_RP_ID":
			return "coffee.example.com", true
		case "COFFEELOG_WEBAUTHN_RP_ORIGINS":
			return "https://coffee.example.com, https://app.example.com ", true
		}
		return "", false
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.PasskeysConfigured() || len(cfg.WebAuthnRPOrigins) != 2 {
		t.Errorf("unexpected WebAuthn config: %+v", cfg)
	}

	// Half-configured WebAuthn fails validation.
	if _, err := loadFrom(func(k string) (string, bool) {
		if k == "COFFEELOG_WEBAUTHN_RP_ID" {
			return "coffee.example.com", true
		}
		return "", false
	}); err == nil {
		t.Fatal("expected error when RP_ID set without RP_ORIGINS")
	}

	// Invalid origin fails validation.
	if _, err := loadFrom(func(k string) (string, bool) {
		switch k {
		case "COFFEELOG_WEBAUTHN_RP_ID":
			return "coffee.example.com", true
		case "COFFEELOG_WEBAUTHN_RP_ORIGINS":
			return "not-a-url", true
		}
		return "", false
	}); err == nil {
		t.Fatal("expected error for invalid WebAuthn origin")
	}
}

func TestLoadOverridesAndNormalization(t *testing.T) {
	env := map[string]string{
		"COFFEELOG_ADDR":         "127.0.0.1:9090",
		"COFFEELOG_DB_PATH":      "/var/lib/coffeelog/app.db",
		"COFFEELOG_BLOB_DIR":     "/var/lib/coffeelog/blobs",
		"COFFEELOG_APP_NAME":     "My Coffee Notes",
		"COFFEELOG_ENV":          " PRODUCTION ",
		"COFFEELOG_LOG_LEVEL":    "DEBUG",
		"COFFEELOG_TOKEN_SECRET": "0123456789abcdef0123456789abcdef",
	}
	cfg, err := loadFrom(func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	})
	if err != nil {
		t.Fatalf("loadFrom overrides failed: %v", err)
	}
	if cfg.Addr != "127.0.0.1:9090" {
		t.Errorf("Addr = %q", cfg.Addr)
	}
	if cfg.DBPath != "/var/lib/coffeelog/app.db" {
		t.Errorf("DBPath = %q", cfg.DBPath)
	}
	if cfg.BlobDir != "/var/lib/coffeelog/blobs" {
		t.Errorf("BlobDir = %q", cfg.BlobDir)
	}
	if cfg.AppName != "My Coffee Notes" {
		t.Errorf("AppName = %q", cfg.AppName)
	}
	if cfg.Env != "production" {
		t.Errorf("Env = %q, want production", cfg.Env)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want debug", cfg.LogLevel)
	}
	if !cfg.CookieSecure {
		t.Errorf("CookieSecure = false, want true in production")
	}
	if cfg.TokenSecret != "0123456789abcdef0123456789abcdef" {
		t.Errorf("unexpected TokenSecret: %q", cfg.TokenSecret)
	}
}

func TestCookieSecureOverrideAndSecretValidation(t *testing.T) {
	cfg, err := loadFrom(func(k string) (string, bool) {
		switch k {
		case "COFFEELOG_ENV":
			return "production", true
		case "COFFEELOG_TOKEN_SECRET":
			return "0123456789abcdef0123456789abcdef", true
		case "COFFEELOG_COOKIE_SECURE":
			return "false", true
		}
		return "", false
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.CookieSecure {
		t.Errorf("CookieSecure = true, want false when explicitly overridden")
	}

	if _, err := loadFrom(func(k string) (string, bool) {
		if k == "COFFEELOG_ENV" {
			return "production", true
		}
		return "", false
	}); err == nil {
		t.Fatal("expected error when COFFEELOG_TOKEN_SECRET missing in production")
	}

	if _, err := loadFrom(func(k string) (string, bool) {
		if k == "COFFEELOG_TOKEN_SECRET" {
			return "too-short", true
		}
		return "", false
	}); err == nil {
		t.Fatal("expected error when COFFEELOG_TOKEN_SECRET is too short")
	}

	if _, err := loadFrom(func(k string) (string, bool) {
		if k == "COFFEELOG_COOKIE_SECURE" {
			return "not-a-bool", true
		}
		return "", false
	}); err == nil {
		t.Fatal("expected error for invalid COFFEELOG_COOKIE_SECURE")
	}
}

func TestLoadBlankFallsBackToDefaults(t *testing.T) {
	cfg, err := loadFrom(func(string) (string, bool) { return "   ", true })
	if err != nil {
		t.Fatalf("loadFrom blank failed: %v", err)
	}
	if cfg.AppName != DefaultAppName || cfg.Env != DefaultEnv {
		t.Errorf("expected defaults for blank values, got %+v", cfg)
	}
}

func TestValidateErrors(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*Config)
		wantErr string
	}{
		{"empty addr", func(c *Config) { c.Addr = "" }, "COFFEELOG_ADDR"},
		{"empty db path", func(c *Config) { c.DBPath = " " }, "COFFEELOG_DB_PATH"},
		{"empty blob dir", func(c *Config) { c.BlobDir = "" }, "COFFEELOG_BLOB_DIR"},
		{"empty app name", func(c *Config) { c.AppName = "" }, "COFFEELOG_APP_NAME"},
		{"bad env", func(c *Config) { c.Env = "staging" }, "COFFEELOG_ENV"},
		{"bad log level", func(c *Config) { c.LogLevel = "trace" }, "COFFEELOG_LOG_LEVEL"},
		{"short token secret", func(c *Config) { c.TokenSecret = "short" }, "COFFEELOG_TOKEN_SECRET"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{
				Addr:     DefaultAddr,
				DBPath:   DefaultDBPath,
				BlobDir:  DefaultBlobDir,
				AppName:  DefaultAppName,
				Env:      DefaultEnv,
				LogLevel: DefaultLogLevel,
			}
			tc.mutate(&cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error %q does not contain %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestParseLogLevel(t *testing.T) {
	want := map[string]slog.Level{
		"debug": slog.LevelDebug,
		"info":  slog.LevelInfo,
		"warn":  slog.LevelWarn,
		"error": slog.LevelError,
	}
	for name, lvl := range want {
		got, err := ParseLogLevel(name)
		if err != nil {
			t.Fatalf("ParseLogLevel(%q) unexpected error: %v", name, err)
		}
		if got != lvl {
			t.Errorf("ParseLogLevel(%q) = %v, want %v", name, got, lvl)
		}
	}
}
