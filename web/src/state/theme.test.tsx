import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { THEME_COLOR_DARK, THEME_COLOR_LIGHT } from "../config/brand";
import { ThemeProvider, useTheme } from "./theme";

function ThemeProbe() {
  const { theme, setTheme } = useTheme();
  return (
    <div>
      <span data-testid="theme-value">{theme}</span>
      <button type="button" onClick={() => setTheme("light")}>
        Light
      </button>
      <button type="button" onClick={() => setTheme("dark")}>
        Dark
      </button>
      <button type="button" onClick={() => setTheme("system")}>
        System
      </button>
    </div>
  );
}

describe("ThemeProvider", () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.documentElement.removeAttribute("data-theme");
    document.head.innerHTML = [
      `<meta name="theme-color" content="${THEME_COLOR_LIGHT}" media="(prefers-color-scheme: light)" />`,
      `<meta name="theme-color" content="${THEME_COLOR_DARK}" media="(prefers-color-scheme: dark)" />`,
    ].join("");
  });

  afterEach(() => {
    document.head.innerHTML = "";
    document.documentElement.removeAttribute("data-theme");
    window.localStorage.clear();
  });

  it("persists theme preference and syncs data-theme and meta theme-color", () => {
    render(
      <ThemeProvider>
        <ThemeProbe />
      </ThemeProvider>,
    );

    expect(screen.getByTestId("theme-value")).toHaveTextContent("system");
    expect(document.documentElement.getAttribute("data-theme")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Dark" }));
    expect(document.documentElement.getAttribute("data-theme")).toBe("dark");
    expect(window.localStorage.getItem("coffeelog.theme")).toBe("dark");
    document.querySelectorAll('meta[name="theme-color"]').forEach((meta) => {
      expect(meta.getAttribute("content")).toBe(THEME_COLOR_DARK);
    });

    fireEvent.click(screen.getByRole("button", { name: "Light" }));
    expect(document.documentElement.getAttribute("data-theme")).toBe("light");
    expect(window.localStorage.getItem("coffeelog.theme")).toBe("light");
    document.querySelectorAll('meta[name="theme-color"]').forEach((meta) => {
      expect(meta.getAttribute("content")).toBe(THEME_COLOR_LIGHT);
    });

    fireEvent.click(screen.getByRole("button", { name: "System" }));
    expect(document.documentElement.getAttribute("data-theme")).toBeNull();
    expect(window.localStorage.getItem("coffeelog.theme")).toBe("system");
    expect(
      document
        .querySelector('meta[name="theme-color"][media="(prefers-color-scheme: light)"]')
        ?.getAttribute("content"),
    ).toBe(THEME_COLOR_LIGHT);
    expect(
      document
        .querySelector('meta[name="theme-color"][media="(prefers-color-scheme: dark)"]')
        ?.getAttribute("content"),
    ).toBe(THEME_COLOR_DARK);
  });
});
