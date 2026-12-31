import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { THEME_COLOR_DARK, THEME_COLOR_LIGHT } from "../config/brand";

export type ThemePreference = "system" | "light" | "dark";

const STORAGE_KEY = "coffeelog.theme";

interface ThemeContextValue {
  theme: ThemePreference;
  setTheme: (next: ThemePreference) => void;
}

const ThemeContext = createContext<ThemeContextValue | null>(null);

function readInitialTheme(): ThemePreference {
  try {
    const saved = window.localStorage.getItem(STORAGE_KEY);
    if (saved === "light" || saved === "dark" || saved === "system") {
      return saved;
    }
  } catch {
    // Ignore storage access errors (private browsing / restricted contexts).
  }
  return "system";
}

function resolveEffectiveColor(theme: ThemePreference): string {
  if (theme === "dark") {
    return THEME_COLOR_DARK;
  }
  if (theme === "light") {
    return THEME_COLOR_LIGHT;
  }
  if (typeof window !== "undefined" && typeof window.matchMedia === "function") {
    return window.matchMedia("(prefers-color-scheme: dark)").matches
      ? THEME_COLOR_DARK
      : THEME_COLOR_LIGHT;
  }
  return THEME_COLOR_LIGHT;
}

function syncThemeColorMeta(theme: ThemePreference): void {
  if (typeof document === "undefined") {
    return;
  }
  const color = resolveEffectiveColor(theme);
  const metas = document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]');
  if (metas.length === 0) {
    return;
  }
  metas.forEach((meta) => {
    const media = meta.getAttribute("media");
    if (theme === "system") {
      if (media === "(prefers-color-scheme: dark)") {
        meta.setAttribute("content", THEME_COLOR_DARK);
      } else if (media === "(prefers-color-scheme: light)") {
        meta.setAttribute("content", THEME_COLOR_LIGHT);
      } else {
        meta.setAttribute("content", color);
      }
    } else {
      meta.setAttribute("content", color);
    }
  });
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<ThemePreference>(readInitialTheme);

  useEffect(() => {
    const root = document.documentElement;
    if (theme === "system") {
      root.removeAttribute("data-theme");
    } else {
      root.setAttribute("data-theme", theme);
    }
    syncThemeColorMeta(theme);
    try {
      window.localStorage.setItem(STORAGE_KEY, theme);
    } catch {
      // Ignore storage write errors.
    }

    if (theme !== "system" || typeof window.matchMedia !== "function") {
      return;
    }
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const handleChange = () => syncThemeColorMeta("system");
    if (typeof mq.addEventListener === "function") {
      mq.addEventListener("change", handleChange);
      return () => mq.removeEventListener("change", handleChange);
    }
    return undefined;
  }, [theme]);

  return (
    <ThemeContext.Provider value={{ theme, setTheme: setThemeState }}>
      {children}
    </ThemeContext.Provider>
  );
}

export function useTheme(): ThemeContextValue {
  const ctx = useContext(ThemeContext);
  if (!ctx) {
    throw new Error("useTheme must be used within ThemeProvider");
  }
  return ctx;
}
