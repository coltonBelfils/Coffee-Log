# ADR-0004: Tentative Visual Design System (Swiss Paper) & Brand Isolation

- **Status:** Accepted (tentative — designed for easy future iteration)
- **Date:** 2026-12-31

## Context

Phase 3 (`COFFEE-11`) explored four restrained, Apple-HIG-inspired visual directions (*Swiss Paper*, *Studio Monochrome*, *Roastery Print*, and *Espresso Slate*) across real app flows in Light and Dark modes, alongside five app name candidates. The user selected **Swiss Paper** and kept **"Coffee Log"** as tentative choices, explicitly prioritizing:
1. Easy future renaming of the app with zero scattered edits.
2. Easy collaborative visual refinement later without rewriting feature components.

## Decision

1. **Tentative aesthetic — Swiss Paper:**
   - Warm stone-paper canvas (`#f6f4ef` light / `#141311` dark), crisp white or warm charcoal elevated cards (`#ffffff` / `#1d1b18`), subtle hairlines, and a single restrained terracotta-roast accent (`#8a4b2a` light / `#d69069` dark).
   - Separate surface and dashed border tokens (`--surface-private`, `--border-private`) distinguish owner-only **My Private Note** panels from shared **Facts** and subjective **Reviews & Observations**.
   - All rating controls retain high-contrast muted semantic colors (`--positive`, `--caution`, `--negative`) per ADR-0003.
   - Numeric metadata uses `font-variant-numeric: tabular-nums`.
   - Motion respects `prefers-reduced-motion: reduce`.
2. **Strict token isolation:**
   - All colors, typography, radii, overlays, and shadows live exclusively in [`web/src/styles/tokens.css`](../../web/src/styles/tokens.css). Application CSS and TSX components must not hardcode hex/rgb colors or inline layout styles.
   - Browser chrome `<meta name="theme-color">` values are centralized in [`web/src/config/brand.ts`](../../web/src/config/brand.ts) and synced dynamically by `ThemeProvider` when switching between `system`, `light`, and `dark`.
3. **Centralized brand configuration:**
   - Backend default app name lives in `internal/config.DefaultAppName` (overridable via `COFFEELOG_APP_NAME` and exposed through `/api/v1/health`).
   - Frontend fallback and dynamic brand usage flow through `web/src/config/brand.ts`, `useAppName()`, and the geometric `BrandMark` component (`web/src/components/ui/BrandMark.tsx`) + matching PWA icon (`web/public/icon.svg`).

## Consequences

- Re-theming the entire app later is primarily a change to `web/src/styles/tokens.css` plus the two theme-color constants in `web/src/config/brand.ts`, `web/index.html`, and `web/vite.config.ts`.
- Renaming the app later requires updating `internal/config.DefaultAppName`, `web/src/config/brand.ts`, `web/index.html`, `web/vite.config.ts`, `api/openapi.yaml`, and `docs/SPEC.md` (no scattered hardcoded UI strings).
