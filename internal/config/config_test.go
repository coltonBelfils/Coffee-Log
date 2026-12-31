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
}

func TestLoadOverridesAndNormalization(t *testing.T) {
	env := map[string]string{
		"COFFEELOG_ADDR":      "127.0.0.1:9090",
		"COFFEELOG_DB_PATH":   "/var/lib/coffeelog/app.db",
		"COFFEELOG_BLOB_DIR":  "/var/lib/coffeelog/blobs",
		"COFFEELOG_APP_NAME":  "My Coffee Notes",
		"COFFEELOG_ENV":       " PRODUCTION ",
		"COFFEELOG_LOG_LEVEL": "DEBUG",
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
