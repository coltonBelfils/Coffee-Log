# Coffee Log — Architecture & Product Specification

> **Status:** Living specification; Phases 0–4 delivered  
> **Provisional Name:** *Coffee Log* (actual name pending — keep brand strings centralized in config for easy rename)  
> **Source of Truth:** This document and ADRs under [`docs/adr/`](adr/)

---

## 1. Overview & Design Goals

Coffee Log is a web app and installable PWA (with a clean path to native apps on iOS, Android, and desktop) for cataloging and reviewing coffee shops, roasters, beans/specific roasts, and individual menu offerings.

Core goals:
- **Solo now, multi-user ready from day one:** Operates cleanly for a single user initially (invite-only mode, minimal UI clutter when one user exists) while storing every subjective record with `user_id` ownership, real auth, and visibility controls.
- **Facts distinct from opinions and private notes:** Shared observable facts, per-user subjective reviews/observations, and strictly private personal reference notes live in separate tables, API fields, and UI zones.
- **Coarse and binary ratings:** Prefer quick, meaningful binary decisions and coarse labeled scales over artificial precision (no decimals, half-stars, or 1–10 ratings).
- **High maintainability and clear boundaries:** Layered Go backend, OpenAPI 3.1 contract as source of truth, strict TypeScript frontend, isolated SQLite stores, and ADRs for key choices.
- **Evolvable UI:** Start with a calm, neutral, Apple-HIG-inspired baseline isolated behind CSS design tokens and base UI primitives so Phase 3 can explore visual mockups and apply a final brand identity without rewriting feature logic.

---

## 2. System Architecture & Technology Stack

```text
+-------------------------------------------------------------------+
|  Web / PWA (React + TypeScript strict + Vite + MapLibre GL)       |
|  Future Native Clients (React Native/Expo, SwiftUI, Kotlin)       |
+------------------------------+------------------------------------+
                               | REST / JSON (/api/v1)
                               | OpenAPI 3.1 contract (api/openapi.yaml)
+------------------------------v------------------------------------+
|  Go Backend (net/http)                                            |
|    internal/httpapi   Handlers, middleware, validation, RFC 7807  |
|    internal/service   Domain rules, authz, revision logging       |
|    internal/store     Interfaces (+ internal/store/sqlite impl)   |
|    internal/media     BlobStore interface (+ local disk impl)     |
|    internal/places    PlaceLookupProvider (Nominatim + Google)    |
+---------------+------------------------------+--------------------+
                |                              |
   +------------v------------+    +------------v------------+
   | SQLite (WAL, STRICT,    |    | Local Disk BlobStore    |
   | FTS5, embedded SQL      |    | (S3/R2 drop-in later)   |
   | migrations)             |    +-------------------------+
   +-------------------------+
```

### Stack Summary
- **Backend:** Go (`net/http`, standard library routing) structured as `httpapi → service → store`.
- **Database:** SQLite with `WAL` journal mode, `foreign_keys = ON`, `busy_timeout`, `STRICT` tables, FTS5 full-text search virtual tables, and numbered embedded SQL migrations (`migrations/`).
  - **Driver:** `modernc.org/sqlite` (confirmed — pure Go, zero CGo, built-in FTS5 without extra build tags). See [ADR-0001](adr/0001-architecture-and-stack.md). The driver import is isolated in `internal/store/sqlite/db.go`.
  - **Postgres portability:** Keep all SQL behind Go store interfaces, use UUIDv7/ULID text IDs, and store timestamps as RFC3339 UTC strings.
- **API Contract:** OpenAPI 3.1 in `api/openapi.yaml`, versioned under `/api/v1`. TypeScript API types are generated directly from this file so backend/frontend drift fails compilation.
- **Frontend (Web/PWA):** TypeScript (`strict: true`), React, Vite, MapLibre GL JS (open vector map engine, customizable styles, native SDK counterparts later), Workbox service worker and PWA manifest (see [Offline & installable app](#offline--installable-app)).
- **Single-Artifact Deployment:** Built `web/dist` assets are embedded into the Go binary via `//go:embed` for self-hosted deployment alongside the SQLite database file and local photo directory.
- **Media Storage (`BlobStore`):** Image binaries are never stored in SQLite. A small `BlobStore` interface (`Put`, `Get`, `Delete`, `Exists`) backs local disk storage now and enables S3/R2 later.
- **Place Lookup (`PlaceLookupProvider`):** Provider-agnostic interface for searching and importing shop metadata (name, address, coordinates, hours/links when available). Ships with **OpenStreetMap/Nominatim** first and adds **Google Places** in Phase 1. Provider-specific IDs are stored in a nullable external references table so shops are never coupled to one provider.

---

## 3. Three-Layer Domain Model

The schema and API strictly separate three kinds of data so subjective opinions never masquerade as facts and private notes can never leak. See [ADR-0002](adr/0002-facts-reviews-and-private-notes.md) for the rationale.

### Layer 1: Canonical Facts (Shared Catalog)

Observable or verifiable attributes of the coffee world. Any authenticated user (subject to role/edit rules) may add or update catalog facts; every mutation records a snapshot/diff in `entity_revisions`.

- **`shops`**
  - Identity: `id`, `name`, `brand_group` (optional, for multi-location chains/roasters), `status` (`open` | `temporarily_closed` | `permanently_closed` | `opening_soon`), `website_url`, `instagram_handle`, `maps_url`, `version`, timestamps.
  - Location: structured address fields, `neighborhood`, `city`, `region`, `postal_code`, `country_code`, `lat`, `lng`, IANA `timezone`.
  - **`stay_format`:** `grab_and_go` | `quick_stop` | `extended_stay` (nullable if unknown). Captures the structural design of the shop — e.g., a walk-up stand vs. a cafe with limited perches vs. a sit-down space built to linger. **No vibe tags** (subjective ambiance descriptors belong in reviews, not catalog facts).
  - Objective practical info:
    - Seating facts: `has_indoor_seating`, `has_outdoor_seating`, seating types (counter, tables, booths, patio, standing), `outlet_access` (`none` | `limited` | `plentiful` | `unknown`).
    - Connectivity & work rules: `has_wifi`, `laptop_policy` (`welcomed` | `zones_only` | `weekdays_only` | `discouraged` | `unknown`).
    - Logistics & access: `has_restroom`, `wheelchair_accessible`, `dog_friendly`, `parking_info`, `transit_info`, `payment_methods`, `price_tier` (`1`–`3` or `1`–`4`, nullable).
  - Offerings & equipment:
    - Coffee methods served (espresso, pour-over/manual brew, batch brew, cold brew, nitro, single-origin espresso, decaf espresso/filter).
    - Drink & food availability: tea/matcha, alternative milks (plus optional upcharge note), pastries/baked goods, full kitchen, vegan/gluten-free options, retail beans/merch.
    - Optional coffee equipment (espresso machine, grinders, on-site roaster link).
  - External place references (`shop_external_refs`): `(shop_id, provider, external_id, raw_metadata_json, fetched_at)` supporting Nominatim and Google Places without lock-in.
- **`shop_hours`**
  - Structured weekly intervals (`day_of_week`, `open_time`, `close_time`, supports split shifts and overnight closing) evaluated against the shop's IANA `timezone` for accurate real-time **"Open now"** filtering, plus `special_hours_note` for holidays or exceptions.
- **`roasters`**
  - Separate entity (`id`, `name`, `city`, `country_code`, `website_url`, `description`, `version`, timestamps). A shop that roasts its own beans links to its roaster record (`roaster_id`); multi-roaster shops reference external roasters cleanly via `shop_beans`.
- **`beans`** (specific roasts/releases)
  - Linked to `roaster_id`: `name`, `roast_level` (`light` | `medium_light` | `medium` | `medium_dark` | `dark`), `roast_style` (`filter` | `espresso` | `omni`), `processing_method` (`washed` | `natural` | `honey` | `anaerobic` | `co_ferment` | `other`), `varietal`, `decaf_method`, `roaster_tasting_notes` (facts printed on the bag — distinct from a user's personal tasting notes), `status` (`in_stock` | `seasonal` | `retired`), `version`, timestamps.
- **`bean_origins`**
  - One-to-many rows per bean (supports blends cleanly): `country`, `region`, `farm_or_producer`, `elevation_meters_min`, `elevation_meters_max`, `percentage` (nullable).
- **`shop_beans`**
  - Links shops to beans carried or served: `availability` (`on_bar` | `retail_bag` | `both` | `past`), `bag_size_grams`, `bag_price_cents`, `currency`, `last_confirmed_at`.
- **`menu_items`**
  - Specific offerings at a shop (e.g., signature drink, seasonal beverage, pour-over offering, pastry), optionally linked to `bean_id`: `category`, `name`, `description`, `price_cents`, `currency`, `availability` (`permanent` | `seasonal` | `discontinued`).
- **`photos`**
  - Metadata in SQLite, binaries in `BlobStore`: `target_type` (`shop` | `roaster` | `bean` | `menu_item` | `visit`), `target_id`, `category` (`exterior` | `interior` | `seating` | `drink` | `food` | `menu` | `bean_bag` | `roast` | `equipment`), `uploaded_by`, `visibility` (`public` | `private`), `blob_key`, `thumb_key`, `mime_type`, `width`, `height`, `size_bytes`, `caption`.
- **`entity_revisions`**
  - Audit trail for shared catalog mutations (`entity_type`, `entity_id`, `version`, `changed_by`, `snapshot_json`, `change_summary`, `created_at`).

#### Explicitly Excluded from Canonical Facts
Because conditions vary by time of day, weather, and personal judgment, the following are **not** stored as canonical `shops` columns:
- **Noise level** (lives in per-user reviews/visit logs)
- **Typical seating availability / crowdedness** (lives in per-user visit logs and optional review observations)
- **Wi-Fi reliability / speed** (whether Wi-Fi *exists* is a fact; how reliable it is belongs in reviews/visits)
- **Atmosphere / vibe** (no vibe tags; subjective impressions belong in prose reviews and optional coarse `atmosphere` rating)

In multi-user mode, the UI may display aggregated *User Observations* (e.g., "Most visits report *Moderate* noise" or "Easy seating on weekday mornings") visually separated from Canonical Facts.

### Layer 2: Subjective Perspectives (Per-User Reviews & Visit Logs)

Every record in this layer carries `user_id` and `visibility` (`public` | `private`). When only one user exists, the UI omits redundant "Community vs. Yours" chrome and surfaces the user's perspective directly.

- **`shop_reviews`** (one living verdict per `(user_id, shop_id)`):
  - `overall_rating` (3-level coarse: `1` Bad / `2` Medium / `3` Good / `null` Not yet rated), `body` (Markdown/plain text), `pros`, `cons`.
  - Optional binary verdicts (`false` Bad/No · `null` Not yet rated · `true` Good/Yes; never a checkbox): `would_return`, `worth_a_detour`.
  - Optional 3-level coarse ratings (`1` / `2` / `3` / `null`): `coffee_quality`, `atmosphere`, `seating_comfort`, `workability`, `service`, `value`, `food_and_menu`.
  - Optional typical observations (3-level coarse): `noise_level`, `seating_availability`, `wifi_reliability`.
- **`bean_reviews`** (one living verdict per `(user_id, bean_id)`):
  - `overall_rating` (3-level coarse: `1` Bad / `2` Medium / `3` Good / `null` Not yet rated), `body`, `personal_tasting_notes` (distinct from `beans.roaster_tasting_notes`), `would_buy_again` (binary: `false` / `null` / `true`).
  - Optional sensory ratings (3-level coarse): `sensory_acidity`, `sensory_sweetness`, `sensory_body`, `sensory_clarity` (prefixed `sensory_` to avoid colliding with review prose `body`).
  - Optional brew log metadata: `brew_method`, `recipe_notes` (dose, yield, grind, water temp, time).
- **`menu_item_reviews`** (one per `(user_id, menu_item_id)`):
  - `rating` (3-level coarse: `1` Bad / `2` Medium / `3` Good / `null` Not yet rated), `would_order_again` (binary: `false` / `null` / `true`), `body`.
- **`visits`** (multiple timestamped check-ins per user per shop):
  - `visited_at` (RFC3339 UTC + local display using shop timezone), `stay_duration` (`grab_and_go` | `short` | `extended`), `what_ordered`, `note`.
  - Time-of-day observations (coarse 3-step, all optional): `seating_availability`, `noise_level`, `wifi_reliability`.
  - Captures how a shop behaves across mornings vs. afternoons vs. weekends without mutating canonical facts.
- **`lists` & `list_items`**
  - Per-user collections with `visibility` (`public` | `private`), supporting built-in defaults (`Favorites`, `Want to Try`, `Visited`) and custom lists.

### Layer 3: Strictly Private Personal Notes (`user_notes`)

A dedicated reference scratchpad for a user to jot down private reminders (e.g., *"Ask for the Ethiopian on bar"*, *"Bring cash for tips"*, *"Avoid the window seats at 3pm"*, *"My best V60 grind setting is 22 clicks"*).

- Schema: `user_notes` keyed uniquely by `(user_id, target_type, target_id)` where `target_type` is `shop` | `roaster` | `bean` | `menu_item`.
- Fields: `body`, `updated_at`, `version`.
- **Hard privacy invariants:**
  - Always scoped to the authenticated `user_id` — no `visibility` toggle that could accidentally expose it.
  - Never returned on shared, public, or other users' endpoints.
  - Never included in FTS5 shared search results (if indexed later, searches must strictly filter by `user_id`) and never aggregated.
  - In the UI, rendered in a clearly labeled **"My Private Note"** container distinct from both Facts and Reviews.

---

## 4. Binary & 3-Level Coarse Rating System

No 1–5 scales, decimals, half-stars, or 1–10 scales. Every rating is **nullable** (`NULL` / `null` = **Not yet rated**) and uses one of two explicit types. See [ADR-0003](adr/0003-rating-scales.md).

- **Binary (`false` / `null` / `true`, stored as `0` / `NULL` / `1`):** Explicit three-state input — **Bad/No**, **Not yet rated**, **Good/Yes**. Negative verdicts carry equal weight to positive ones; never represent a binary rating as a single checkbox (which conflates "unrated" with "no").
- **3-Level Coarse (`1` / `2` / `3` / `null`):** **Bad (or Low/Scarce/Quiet)**, **Medium (or Fine/Moderate)**, **Good (or High/Easy/Loud)**, **Not yet rated**.

All sub-ratings are optional (progressive disclosure). After real-world usage, overlapping binary and 3-level dimensions may be pared down if any feel redundant.

| Entity | Dimension | Type | Values / Labels (`NULL` = Not yet rated) |
| --- | --- | --- | --- |
| Shop Review | `overall_rating` | 3-level (`1`–`3`) | `Bad` / `Medium` / `Good` |
| Shop Review | `coffee_quality` | 3-level (`1`–`3`) | `Bad` / `Medium` / `Good` |
| Shop Review | `would_return` | Binary | `No` / `Not yet rated` / `Yes` |
| Shop Review | `worth_a_detour` | Binary | `No` / `Not yet rated` / `Yes` |
| Shop Review | `atmosphere` | 3-level (`1`–`3`) | `Off` / `Pleasant` / `Special` |
| Shop Review | `seating_comfort` | 3-level (`1`–`3`) | `Poor` / `Fine` / `Great` |
| Shop Review | `workability` | 3-level (`1`–`3`) | `Not for work` / `Passable` / `Great for work` |
| Shop Review | `service` | 3-level (`1`–`3`) | `Rough` / `Fine` / `Warm` |
| Shop Review | `value` | 3-level (`1`–`3`) | `Overpriced` / `Fair` / `Great value` |
| Shop Review | `food_and_menu` | 3-level (`1`–`3`) | `Weak` / `Solid` / `Standout` |
| Shop Review / Visit | `noise_level` *(observation)* | 3-level (`1`–`3`) | `Quiet` / `Moderate` / `Loud` |
| Shop Review / Visit | `seating_availability` *(observation)* | 3-level (`1`–`3`) | `Scarce` / `Moderate` / `Easy` |
| Shop Review / Visit | `wifi_reliability` *(observation)* | 3-level (`1`–`3`) | `Unreliable` / `Fine` / `Fast` |
| Bean Review | `overall_rating` | 3-level (`1`–`3`) | `Bad` / `Medium` / `Good` |
| Bean Review | `would_buy_again` | Binary | `No` / `Not yet rated` / `Yes` |
| Bean Review | `sensory_acidity`, `sensory_sweetness`, `sensory_body`, `sensory_clarity` | 3-level (`1`–`3`) | `Low` / `Medium` / `High` |
| Menu Item Review | `rating` | 3-level (`1`–`3`) | `Bad (Skip)` / `Medium (Good)` / `Good (Must-order)` |
| Menu Item Review | `would_order_again` | Binary | `No` / `Not yet rated` / `Yes` |

---

## 5. Auth & Multi-User Model

- **`users`:** `id`, `email` (or username), `display_name`, `password_hash` (Argon2id), `role` (`admin` | `member`), `created_at`.
- **First-run bootstrap:** When zero users exist, a dedicated bootstrap endpoint/screen creates the initial `admin` account. Once created, bootstrap is permanently disabled.
- **Invite-only registration:** Additional users register via single-use or bounded-use `invites` (`token_hash`, `created_by`, `expires_at`, `used_by`, `used_at`). Admins create, share (as a link or a code) and revoke them on the Account page.
- **Dual auth transport (web + future native):**
  - Web/PWA: `HttpOnly`, `SameSite=Lax`, `Secure` (in production) session cookies backed by a `sessions` table.
  - Native clients: `Authorization: Bearer <access_token>` plus rotating `refresh_tokens` stored hashed in SQLite.
- **Passkeys (WebAuthn/FIDO2) alongside email/password** *(planned right after Phase 0 in `COFFEE-16`)*:
  - Supports both discoverable ("Sign in with Passkey") and email-hinted WebAuthn authentication alongside email/password sign-in.
  - Multiple device credentials per user (`webauthn_credentials`, `webauthn_challenges`), RP ID/origin configuration, cookie or native token issuance on sign-in, and protection against removing a user's last usable sign-in factor.
- **Visibility rules:**
  - `user_notes`: always strictly owner-only.
  - Reviews, visits, lists, and photos: `visibility = 'private'` visible only to owner; `visibility = 'public'` visible to authenticated users on the instance (and included in aggregates when `user_count > 1`).

---

## 6. API & Client Strategy

- **Base path:** `/api/v1`
- **Contract:** `api/openapi.yaml` (OpenAPI 3.1), validated in CI/Makefile, with generated TypeScript types under `web/src/api/`.
- **Error format:** RFC 7807 `application/problem+json` (`type`, `title`, `status`, `detail`, `errors`).
- **Pagination:** Keyset/cursor pagination (`limit`, `cursor`, `next_cursor`) on list endpoints so results stay stable under concurrent writes.
- **Optimistic concurrency:** Mutable catalog entities (`shops`, `roasters`, `beans`, `menu_items`, `user_notes`) include an integer `version`; updates accept/validate expected version and return `409 Conflict` on mismatch.
- **Key endpoints (high level):**
  - `/auth/*` — bootstrap, login, logout, session refresh, me, passkeys, invites (admin: create, list, revoke).
  - `/shops`, `/shops/{id}`, `/shops/{id}/hours`, `/shops/{id}/revisions`, `/shops/{id}/beans`, `/shops/{id}/menu-items`, `/shops/{id}/reviews`, `/shops/{id}/visits`.
  - `/roasters`, `/roasters/{id}`, `/roasters/{id}/revisions`.
  - `/beans`, `/beans/{id}`, `/beans/{id}/revisions`, `/beans/{id}/reviews`.
  - `/menu-items/{id}`, `/menu-items/{id}/revisions`, `/menu-items/{id}/reviews`.
  - `/visits`, `/visits/{id}`, `/notes/{targetType}/{targetId}` (owner only).
  - `/lists`, `/lists/{id}`, `/lists/{id}/items/{targetType}/{targetId}`, `/photos`, `/photos/{id}/file`, `/photos/{id}/thumb`.
  - `/search` — FTS5 unified search across shops, roasters, beans, and public reviews.
  - `/places/search` & `/places/{provider}/{externalId}` — `PlaceLookupProvider` endpoints (Nominatim first, Google Places in Phase 1).

### Offline & installable app

The web app installs as a PWA and stays readable without a connection. It does not queue changes: saving offline fails at once with a plain message and the form keeps its text.

Rules live in `web/src/pwa/runtimeCaching.ts` (first match wins):

| Request | Strategy | Why |
| --- | --- | --- |
| `/api/v1/auth/*`, `/api/v1/notes/*` | Network only | Credentials and private notes are never written to disk. |
| `/search`, `/places/*`, any read with `q=` | Not handled | Old results aren't useful, and what someone typed shouldn't be stored. |
| Photo files and thumbnails | Stale while revalidate | A photo's content never changes under its ID. |
| Other API reads | Network first (10 s limit) | Fresh when possible, saved copy otherwise. Only `200` JSON is saved. |
| Map styles, tiles, fonts | Stale while revalidate | From the configured map hosts (`VITE_MAP_STYLE_LIGHT/DARK`). |

- **Private notes stay off the device.** Shop, roaster, bean, and menu item details embed the caller's `my_note`, so the service worker removes it before saving and marks the copy `my_note_withheld`. The note panel then says the note isn't available offline rather than showing an empty note that could overwrite the real one.
- **What is saved is still personal.** Saved copies include the signed-in person's private reviews, visits, and lists, unencrypted in the browser's own storage. Signing out, signing in, an expired session, or **Remove saved copies** on the Account page deletes every `coffeelog-offline-*` cache. The first three also clear what is loaded in memory.
- **Opening the app offline.** Sign-in state is never cached, so the app remembers who was last signed in (name, email, role; no credentials) in `localStorage` and opens for them when the server can't be reached. Signing out forgets them. Signing out itself needs a connection, because only the server can end the session.
- **Knowing the connection state.** Saved copies carry an `X-Offline-Copy` header. The API client uses it, plus failed requests and proxy gateway errors, to tell "offline" from "can't reach the server". The status bar shows which one applies, and everything on screen reloads once the server answers.
- **Updates wait for the person.** A new version is announced in the status bar and applied on **Reload**, so an update never discards a half-written review.
- **HTTPS is required** for offline use and installing (browsers exempt `localhost`). Without it the app works normally online, and the Account page says why offline reading isn't available.

---

## 7. UI/UX Direction & Token Architecture

Both the visual identity (**Swiss Paper**, tentative) and name (**Coffee Log**, tentative) are isolated so future collaborative design iterations and renames stay low-friction. See [ADR-0004](adr/0004-visual-design-and-brand.md).

Design principles:
- **Swiss Paper baseline (tentative):** Warm stone-paper neutral surfaces (`#f6f4ef` light / `#141311` dark), crisp cards, subtle hairline dividers, a single restrained terracotta-roast accent (`#8a4b2a` light / `#d69069` dark), and `tabular-nums` for aligned metadata.
- **Apple-HIG-inspired craft without Apple-specific chrome:** Prioritize clarity, clear typographic hierarchy, generous whitespace, predictable navigation, ≥44px touch targets on mobile, strong contrast, and keyboard/screen-reader accessibility.
- **Avoid generic AI-styled aesthetics:** No loud gradients, decorative glow effects, gratuitous emoji labels, cluttered bento-card soup, or unnecessary icons.
- **Clear visual separation of the 3 data layers:** On every detail page, visually distinguish **Facts** (structured spec/info rows), **My Private Note** (recessed owner-only area labeled with a lock icon and plain privacy copy), and **Reviews & Visit Observations** (opinions and time-of-day observations).
- **Progressive disclosure:** Keep quick logging effortless (shop name + overall rating or binary verdict + optional visit note), with detailed sub-ratings, catalog specs, and brew recipes neatly collapsible.
- **Style & brand isolation:** Centralize all colors, spacing, radii, typography, overlays, elevation, and motion tokens in `web/src/styles/tokens.css`; wrap core controls in `web/src/components/ui/`; centralize brand strings and theme colors in `internal/config/config.go` and `web/src/config/brand.ts` (plus the geometric `BrandMark` SVG component and `web/public/icon.svg`).

---

## 8. Repository Layout & Phased Roadmap

```text
/
├── api/
│   └── openapi.yaml          # OpenAPI 3.1 contract (source of truth)
├── cmd/
│   └── server/main.go        # Go server entrypoint
├── docs/
│   ├── SPEC.md               # This document
│   └── adr/                  # Architecture Decision Records
├── internal/
│   ├── auth/                 # Argon2id, sessions, tokens, invites
│   ├── config/               # Env/file configuration (incl. app brand name)
│   ├── httpapi/              # Handlers, middleware, SPA embedding
│   ├── media/                # BlobStore interface + local disk impl
│   ├── places/               # PlaceLookupProvider (Nominatim, Google)
│   ├── service/              # Business logic, authz, revision snapshots
│   └── store/
│       └── sqlite/           # SQLite DB init, migrations, repositories
├── migrations/               # Embedded sequential SQL migrations
├── web/                      # React + TypeScript + Vite PWA
│   └── src/
│       ├── api/              # Generated OpenAPI types & client helpers
│       ├── components/ui/    # Neutral HIG-inspired base primitives
│       └── styles/tokens.css # Isolated design tokens (light/dark)
└── native/                   # Future native client apps (out of scope for now)
```

### Delivery Phases (tracked in `ptm` project `COFFEE`)
- **Phase 0 (`COFFEE-1`):** Spec & ADRs, Go/SQLite scaffold + migrations, OpenAPI 3.1 contract + TS typegen, initial schema + FTS5, auth/bootstrap/invites, `BlobStore` local media layer, React/TS/Vite PWA shell with neutral HIG tokens and embedded serving.
- **Phase 1 (`COFFEE-9`):** Coffee shops CRUD + revision history, structured hours + timezone-aware *Open now*, `stay_format` & objective facts, coarse/binary shop reviews, categorized photos, FTS5 search, MapLibre GL + Nominatim lookup, and Google Places `PlaceLookupProvider`.
- **Phase 2 (`COFFEE-10`):** Roasters & beans/roasts catalog, top-level Beans Library with filters, bean reviews & brew recipes, menu offering reviews, visit check-in diary, and private `user_notes`.
- **Phase 3 (`COFFEE-11`):** Visual design exploration mockups (4 HIG-aligned directions), tentative Swiss Paper token system + ADR-0004, centralized tentative "Coffee Log" brand + geometric SVG mark, and desktop/mobile UI/accessibility polish.
- **Phase 4 (`COFFEE-12`):** Offline reading and installable PWA, custom lists/collections with save-to-list on shops, beans, roasters, and menu items, invite management, community summaries of reviews and visit observations (hidden while there is one user), and edit history with field-by-field changes.
