# ADR-0002: Separate Canonical Facts, Subjective Reviews/Visits, and Private Notes

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

In most review apps, objective venue information, time-varying user impressions (like noise or crowdedness), subjective ratings, and personal reminders are mixed together on a single entity record. That creates three serious problems as soon as a second user joins or a shop is visited more than once:

1. **Disagreement over "facts":** Putting subjective attributes (e.g. `vibe` tags or a single `noise_level` column) on `shops` forces one user's impression—or one quiet Tuesday morning—to overwrite everyone else's experience.
2. **Staleness and ambiguity:** Wi-Fi *existing* is a verifiable fact; Wi-Fi *reliability* varies by seat and day. Seating *existing* is a fact; *how easy it is to get a seat* depends on when you visit.
3. **Privacy leakage:** Users need a place to keep personal reference notes about a shop, roaster, bean, or item without publishing them to other users or mixing them into reviews.

## Decision

Partition all domain data into three explicit layers across SQLite tables, API endpoints, and UI presentation:

1. **Layer 1 — Canonical Facts (Shared Catalog)**
   - Observable or verifiable metadata: `shops` (identity, address, `lat`/`lng`, `timezone`, practical amenities, offerings, equipment), `shop_hours`, `roasters`, `beans` (including `roaster_tasting_notes` printed on the bag), `bean_origins`, `shop_beans`, `menu_items`, and categorized `photos`.
   - **`stay_format` replaces vibe tags:** Shops carry a single optional structural enum: `grab_and_go` | `quick_stop` | `extended_stay`. Vibe tags are explicitly removed from the domain model; qualitative atmosphere impressions belong in reviews.
   - All shared catalog edits record an immutable entry in `entity_revisions`.

2. **Layer 2 — Subjective Perspectives (Per-User Reviews & Visit Logs)**
   - Owned by `user_id` with `visibility` (`public` | `private`): `shop_reviews`, `bean_reviews` (including `personal_tasting_notes` and brew recipes), `menu_item_reviews`, `visits`, and `lists`.
   - Time-varying observations—`noise_level`, `seating_availability`, and `wifi_reliability`—live on `visits` (and optionally as typical impressions on `shop_reviews`), never on `shops`.
   - When `user_count == 1`, the UI hides multi-user comparison chrome. When `user_count > 1`, aggregated observations display separately from Canonical Facts (e.g. "Observed from 6 visits").

3. **Layer 3 — Strictly Private Personal Notes (`user_notes`)**
   - Dedicated table uniquely keyed by `(user_id, target_type, target_id)` supporting `shop`, `roaster`, `bean`, and `menu_item`.
   - **Hard privacy invariants:**
     - No `visibility` column (always owner-only).
     - Served only through owner-scoped endpoints authenticated for `user_id`.
     - Never returned in shared/public catalog payloads, never aggregated, and never exposed in shared FTS5 search results.
     - Visually isolated in the UI under an explicit "My Private Note" section distinct from Facts and Reviews.

## Consequences

- **Cleaner schema and UI:** Users immediately know what is an editable catalog fact, what is an opinion or time-of-day observation, and what is strictly their private scratchpad.
- **Safer multi-user expansion:** Adding a second user requires no data migration or untangling of mixed facts/opinions.
- **Slightly more explicit API payloads:** Shop/bean/roaster detail screens compose canonical facts, optional review/observation summaries, and the caller's private note without merging them into one ambiguous bag of fields.
