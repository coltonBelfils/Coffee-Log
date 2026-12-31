import { render, screen, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { describe, expect, it } from "vitest";
import { AppShell } from "./AppShell";

describe("AppShell", () => {
  it("renders skip link, brand mark, app name, and 5 mobile icon tabs with active state", () => {
    render(
      <MemoryRouter initialEntries={["/roasters"]}>
        <Routes>
          <Route element={<AppShell appName="Coffee Log" />}>
            <Route path="/roasters" element={<div>Roasters content</div>} />
          </Route>
        </Routes>
      </MemoryRouter>,
    );

    expect(screen.getByRole("link", { name: "Skip to main content" })).toHaveAttribute(
      "href",
      "#main-content",
    );
    expect(screen.getByRole("main")).toHaveAttribute("id", "main-content");
    expect(screen.getByRole("link", { name: "Coffee Log" })).toHaveAttribute("href", "/");

    const mobileNav = screen.getByRole("navigation", { name: "Primary mobile" });
    const tabs = within(mobileNav).getAllByRole("link");
    expect(tabs).toHaveLength(5);
    expect(within(mobileNav).getByRole("link", { name: "Beans" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });
});
