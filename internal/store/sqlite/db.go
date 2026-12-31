package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // Isolated SQLite driver import (ADR-0001).
)

// DriverName is the database/sql driver registered by modernc.org/sqlite.
const DriverName = "sqlite"

// Open opens a SQLite database with required connection pragmas and pool settings.
// Supported inputs include ":memory:", filesystem paths, and "file:" URIs.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, fmt.Errorf("sqlite dsn must not be empty")
	}

	resolvedDSN, isMemory, err := prepareDSN(dsn)
	if err != nil {
		return nil, err
	}

	db, err := sql.Open(DriverName, resolvedDSN)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}

	if isMemory {
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
	} else {
		db.SetMaxOpenConns(8)
		db.SetMaxIdleConns(4)
	}

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite database: %w", err)
	}
	return db, nil
}

func prepareDSN(dsn string) (string, bool, error) {
	if dsn == ":memory:" {
		return "file::memory:?" + defaultPragmas(true), true, nil
	}

	if strings.HasPrefix(dsn, "file:") {
		u, err := url.Parse(dsn)
		if err != nil {
			return "", false, fmt.Errorf("parse sqlite URI %q: %w", dsn, err)
		}
		q := u.Query()
		isMemory := strings.EqualFold(q.Get("mode"), "memory") || u.Opaque == ":memory:" || u.Path == ":memory:"
		if !isMemory {
			fsPath := u.Path
			if fsPath == "" {
				fsPath = u.Opaque
			}
			if fsPath != "" {
				if err := os.MkdirAll(filepath.Dir(fsPath), 0o755); err != nil {
					return "", false, fmt.Errorf("create sqlite parent directory: %w", err)
				}
			}
		}
		existing := make(map[string]bool)
		for _, p := range q["_pragma"] {
			name, _, _ := strings.Cut(strings.TrimSpace(strings.ToLower(p)), "(")
			existing[name] = true
		}
		for _, pragma := range pragmaList(isMemory) {
			name, _, _ := strings.Cut(strings.ToLower(pragma), "(")
			if !existing[name] {
				q.Add("_pragma", pragma)
			}
		}
		u.RawQuery = q.Encode()
		return u.String(), isMemory, nil
	}

	absPath, err := filepath.Abs(dsn)
	if err != nil {
		return "", false, fmt.Errorf("resolve sqlite path %q: %w", dsn, err)
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return "", false, fmt.Errorf("create sqlite parent directory: %w", err)
	}
	u := &url.URL{
		Scheme:   "file",
		Path:     filepath.ToSlash(absPath),
		RawQuery: defaultPragmas(false),
	}
	return u.String(), false, nil
}

func pragmaList(isMemory bool) []string {
	pragmas := []string{
		"busy_timeout(5000)",
		"foreign_keys(ON)",
		"temp_store(MEMORY)",
	}
	if !isMemory {
		pragmas = append(pragmas, "journal_mode(WAL)", "synchronous(NORMAL)")
	}
	return pragmas
}

func defaultPragmas(isMemory bool) string {
	q := url.Values{}
	for _, p := range pragmaList(isMemory) {
		q.Add("_pragma", p)
	}
	return q.Encode()
}
