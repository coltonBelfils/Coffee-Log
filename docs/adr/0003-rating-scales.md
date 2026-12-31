# ADR-0003: Binary and 3-Level Coarse Rating Scales

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

Overly granular rating systems (1–5 stars, half-stars, 1–10 scales, or 0–100 scores on everyday cafe visits) create false precision, redundancy, and decision fatigue. When reviewing quickly on mobile—or revisiting a rating months later—coarse honest buckets capture the real signal far better.

Critically, a **binary rating is not a checkbox**: recording a negative verdict (*bad / no*) is just as important as recording a positive verdict (*good / yes*), and both are distinct from *not yet rated*.

## Decision

Use **only two nullable rating types** across the entire application, with **no 1–5 scales, decimals, half-stars, or 1–10 scales**. `NULL` / `null` always means **Not yet rated**. All ratings are optional (progressive disclosure).

### 1. Binary Rating (`INTEGER CHECK (val IN (0, 1))`, nullable; API: `boolean | null`)
Explicit three-state control:
- `0` / `false`: **Bad / No** (explicit negative verdict — equally first-class with positive)
- `NULL` / `null`: **Not yet rated**
- `1` / `true`: **Good / Yes**

Never render as a single checkbox (which blurs *Not yet rated* and *No*).

Dimensions:
- Shop Review: `would_return`, `worth_a_detour`
- Bean Review: `would_buy_again`
- Menu Item Review: `would_order_again`

### 2. Three-Level Coarse Rating (`INTEGER CHECK (val IN (1, 2, 3))`, nullable; API: `1 | 2 | 3 | null`)
Explicit four-state control (*Bad / Medium / Good / Not yet rated*):
- `1`: **Bad** (or *Low / Scarce / Quiet*, depending on dimension)
- `2`: **Medium** (or *Fine / Moderate*)
- `3`: **Good** (or *High / Easy / Loud*)
- `NULL` / `null`: **Not yet rated**

Dimensions:
- Shop Review headline: `overall_rating`, `coffee_quality` (`1 = Bad`, `2 = Medium`, `3 = Good`)
- Shop Review sub-ratings:
  - `atmosphere`: `1 = Off`, `2 = Pleasant`, `3 = Special`
  - `seating_comfort`: `1 = Poor`, `2 = Fine`, `3 = Great`
  - `workability`: `1 = Not for work`, `2 = Passable`, `3 = Great for work`
  - `service`: `1 = Rough`, `2 = Fine`, `3 = Warm`
  - `value`: `1 = Overpriced`, `2 = Fair`, `3 = Great value`
  - `food_and_menu`: `1 = Weak`, `2 = Solid`, `3 = Standout`
- Shop Review & Visit observations (subjective / time-varying):
  - `noise_level`: `1 = Quiet`, `2 = Moderate`, `3 = Loud`
  - `seating_availability`: `1 = Scarce`, `2 = Moderate`, `3 = Easy`
  - `wifi_reliability`: `1 = Unreliable`, `2 = Fine`, `3 = Fast`
- Bean Review headline & sensory traits:
  - `overall_rating`: `1 = Bad`, `2 = Medium`, `3 = Good`
  - `sensory_acidity`, `sensory_sweetness`, `sensory_body`, `sensory_clarity`: `1 = Low`, `2 = Medium`, `3 = High`
- Menu Item Review:
  - `rating`: `1 = Bad (Skip)`, `2 = Medium (Good)`, `3 = Good (Must-order)`

## Future Refinement

After real-world usage, we expect to revisit whether any overlap between binary verdicts (e.g., `would_return`, `would_buy_again`, `would_order_again`) and 3-level ratings (`overall_rating`, `rating`) feels redundant and pare down dimensions cleanly if so.

## Multi-User Aggregation Notes

- Store nullable integer values directly in SQLite with `CHECK` constraints enforcing valid bounds (`0, 1` for binary; `1, 2, 3` for 3-level).
- Exclude `NULL` (*Not yet rated*) values from all counts and ratios.
- In multi-user mode, prefer honest distributions over false precision: separate positive/negative counts for binary ratings (e.g. `4 Yes · 1 No`) and bucket counts or mode labels for 3-level ratings (e.g. `Moderate (4 of 6 visits)`).

## Consequences

- Zero 1–5 scales anywhere in schema, OpenAPI, or UI.
- Negative binary ratings are preserved explicitly and never lost among unrated records.
- UI controls stay fast and thumb-friendly on mobile (explicit negative/clear/positive segmented controls and 3-option coarse selectors).
- OpenAPI schemas and SQLite `CHECK` constraints strictly enforce valid bounds at every boundary.
