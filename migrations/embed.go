package migrations

import "embed"

// FS embeds sequential SQLite migration files (NNNN_description.sql).
//
//go:embed *.sql
var FS embed.FS
