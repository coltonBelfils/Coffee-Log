import type { ThemePreference } from "../state/theme";

export const MAP_STYLES = {
  light:
    (import.meta.env.VITE_MAP_STYLE_LIGHT as string | undefined) ||
    "https://tiles.openfreemap.org/styles/positron",
  dark:
    (import.meta.env.VITE_MAP_STYLE_DARK as string | undefined) ||
    "https://tiles.openfreemap.org/styles/dark",
} as const;

export function resolveMapStyle(theme: ThemePreference): string {
  if (theme === "dark") {
    return MAP_STYLES.dark;
  }
  if (theme === "light") {
    return MAP_STYLES.light;
  }
  if (
    typeof window !== "undefined" &&
    typeof window.matchMedia === "function" &&
    window.matchMedia("(prefers-color-scheme: dark)").matches
  ) {
    return MAP_STYLES.dark;
  }
  return MAP_STYLES.light;
}
