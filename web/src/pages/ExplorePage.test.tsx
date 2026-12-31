import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Shop } from "../api/client";
import { ThemeProvider } from "../state/theme";
import { ExplorePage } from "./ExplorePage";

const shopOne: Shop = {
  id: "s1",
  name: "Heart Roasters",
  status: "open",
  city: "Portland",
  neighborhood: "Kerns",
  stay_format: "quick_stop",
  open_now: true,
  lat: 45.522,
  lng: -122.658,
  facts: { has_wifi: true, has_outdoor_seating: false },
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

const shopTwo: Shop = {
  id: "s2",
  name: "Coava Coffee",
  status: "open",
  city: "Portland",
  neighborhood: "Central Eastside",
  stay_format: "extended_stay",
  open_now: false,
  lat: 45.513,
  lng: -122.662,
  facts: { has_wifi: false, has_outdoor_seating: true },
  version: 1,
  created_at: "2026-01-02T00:00:00Z",
  updated_at: "2026-01-02T00:00:00Z",
};

function renderExplore(initialUrl = "/") {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={qc}>
      <ThemeProvider>
        <MemoryRouter initialEntries={[initialUrl]}>
          <ExplorePage />
        </MemoryRouter>
      </ThemeProvider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("ExplorePage", () => {
  it("renders shops, toggles structured filters, searches, and loads next page", async () => {
    const requestedUrls: URL[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const rawUrl = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      const url = new URL(rawUrl);
      requestedUrls.push(url);

      if (url.pathname === "/api/v1/shops") {
        const cursor = url.searchParams.get("cursor");
        if (cursor === "page-2") {
          return new Response(
            JSON.stringify({ items: [shopTwo], page: { next_cursor: null } }),
            { status: 200, headers: { "Content-Type": "application/json" } },
          );
        }
        return new Response(
          JSON.stringify({
            items: [shopOne],
            page: { next_cursor: url.searchParams.get("q") ? null : "page-2" },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response(JSON.stringify({ status: 404, title: "Not Found", type: "about:blank" }), {
        status: 404,
        headers: { "Content-Type": "application/problem+json" },
      });
    });

    renderExplore();

    expect(await screen.findByRole("link", { name: "Heart Roasters" })).toBeInTheDocument();
    expect(screen.getByText("1 shop · facts separated from ratings")).toBeInTheDocument();

    // Load more cursor pagination.
    fireEvent.click(screen.getByRole("button", { name: "Load more" }));
    expect(await screen.findByRole("link", { name: "Coava Coffee" })).toBeInTheDocument();
    expect(requestedUrls.some((u) => u.searchParams.get("cursor") === "page-2")).toBe(true);

    // Toggle structured filters.
    fireEvent.click(screen.getByRole("button", { name: "Open now" }));
    fireEvent.click(screen.getByRole("button", { name: "Grab & Go" }));
    fireEvent.click(screen.getByRole("button", { name: "Wi-Fi" }));
    fireEvent.click(screen.getByRole("button", { name: "Outdoor seating" }));

    await waitFor(() => {
      const match = requestedUrls.find(
        (u) =>
          u.searchParams.get("open_now") === "true" &&
          u.searchParams.get("stay_format") === "grab_and_go" &&
          u.searchParams.get("has_wifi") === "true" &&
          u.searchParams.get("has_outdoor_seating") === "true",
      );
      expect(match).toBeDefined();
    });

    // Submit search query immediately via form submit.
    const searchInput = screen.getByLabelText("Search coffee shops");
    fireEvent.change(searchInput, { target: { value: "Heart" } });
    fireEvent.submit(searchInput.closest("form")!);

    await waitFor(() => {
      expect(requestedUrls.some((u) => u.searchParams.get("q") === "Heart")).toBe(true);
    });

    // Mobile view toggle updates split modifier.
    fireEvent.click(screen.getByRole("button", { name: "Map" }));
    expect(screen.getByRole("button", { name: "Map" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("button", { name: "List" })).toHaveAttribute("aria-pressed", "false");

    // Clear filters resets params.
    fireEvent.click(screen.getByRole("button", { name: "Clear filters" }));
    await waitFor(() => {
      expect(screen.getByLabelText("Search coffee shops")).toHaveValue("");
      expect(screen.getByRole("button", { name: "Open now" })).toHaveAttribute("aria-pressed", "false");
    });
  });

  it("shows empty and filtered-empty states cleanly", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation(async () => {
      return new Response(
        JSON.stringify({ items: [], page: { next_cursor: null } }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    });

    const { unmount } = renderExplore("/");
    expect(await screen.findByText("No coffee shops yet")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Add your first shop" })).toHaveAttribute(
      "href",
      "/shops/new",
    );
    unmount();

    renderExplore("/?has_wifi=true");
    expect(await screen.findByText("No shops match these filters")).toBeInTheDocument();
  });

  it("shows error notice when the shop query fails", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation(async () => {
      return new Response(
        JSON.stringify({
          type: "about:blank",
          title: "Internal Server Error",
          status: 500,
          detail: "database unavailable",
        }),
        { status: 500, headers: { "Content-Type": "application/problem+json" } },
      );
    });

    renderExplore();
    expect(await screen.findByRole("alert")).toHaveTextContent("database unavailable");
    expect(screen.getByRole("heading", { name: "Explore" })).toBeInTheDocument();
  });
});
