# ADR-0001: Architecture and Technology Stack

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

Coffee Log starts as a self-hosted single-user web app/PWA for cataloging and reviewing coffee shops, roasters, beans/roasts, and menu offerings. Over time it must support multiple users and future native apps across iOS, Android, and desktop. The user prefers Go + SQLite and prioritizes code quality, maintainability, and an architecture that avoids dead ends.

## Decision

1. **Backend: Go (`net/http`) with strict layering (`httpapi → service → store`).**
   - Explicit types, minimal framework magic, fast `go test -race ./...`, and single-binary deployment.
   - Standard library routing keeps dependencies small and long-lived.

2. **Database: SQLite (WAL, `foreign_keys = ON`, `STRICT` tables, FTS5, embedded sequential migrations).**
   - All SQL is isolated behind Go store interfaces in `internal/store`.
   - Use UUIDv7/ULID text IDs and RFC3339 UTC timestamps so migrating to PostgreSQL later is a store implementation swap rather than a domain rewrite.

3. **API-First Contract: OpenAPI 3.1 (`api/openapi.yaml`) under `/api/v1`.**
   - REST + JSON with RFC 7807 error responses (`application/problem+json`) and cursor pagination.
   - Dual auth transport: HttpOnly session cookies for web/PWA, Bearer access + rotating refresh tokens for future native apps.
   - TypeScript types are generated directly from `api/openapi.yaml`; future Swift/Kotlin/React Native clients can generate clients from the same spec.

4. **Frontend: TypeScript (`strict: true`) + React + Vite PWA + MapLibre GL.**
   - TypeScript catches drift across a rich multi-entity domain and pairs directly with OpenAPI codegen.
   - React + Vite provides mature accessibility primitives, testing tooling, and a clean PWA path.
   - Built assets embed into the Go binary via `//go:embed`.
   - MapLibre GL avoids proprietary map lock-in and keeps open-source native SDK parity later.

5. **Media Storage: `BlobStore` interface outside SQLite.**
   - Local disk storage initially (safe paths, MIME/size checks, generated thumbnails), swappable to S3/R2 later without schema changes.

6. **Place Lookup: `PlaceLookupProvider` abstraction.**
   - Ships with OpenStreetMap/Nominatim first (free, zero API keys).
   - Designed to add Google Places soon in Phase 1 without tying shop records to any single provider.

## SQLite Driver Decision: `modernc.org/sqlite`

Two drivers satisfy `database/sql` and are isolated to `internal/store/sqlite/db.go` (~10 lines to swap):

| Option | Advantages | Trade-offs |
| --- | --- | --- |
| **`modernc.org/sqlite`** *(Chosen)* | Pure Go, zero CGo. FTS5 built in with no extra build tags. Simple cross-compilation and fast, frictionless `go test -race ./...` and CI/Docker builds. Already proven in sibling project `Project-Task-Manager`. | Slightly higher CPU overhead on extreme write-heavy microbenchmarks compared to C SQLite (unlikely to matter at Coffee Log's scale). |
| **`mattn/go-sqlite3`** | Battle-tested CGo wrapper over official C SQLite; slightly faster raw throughput and access to full C SQLite ecosystem. | Requires CGo (`gcc` is installed locally) and `-tags fts5` on every build/test command; complicates cross-compilation and container builds. |

**Decision:** Use `modernc.org/sqlite`, keeping the driver import isolated solely in `internal/store/sqlite/db.go` so swapping later remains trivial behind `database/sql`.

## Consequences

- Single Go binary handles API, embedded web SPA, migrations, and local photo serving.
- Adding a native app requires zero backend redesign because `/api/v1` is client-agnostic and token-ready.
- External services (blob storage, place search) stay pluggable behind small interfaces.
