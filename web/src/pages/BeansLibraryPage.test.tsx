import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { BeansLibraryPage } from "./BeansLibraryPage";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("BeansLibraryPage", () => {
  it("renders beans and passes structured filters to GET /api/v1/beans", async () => {
    const requestedUrls: string[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = new URL(
        typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url,
      );
      requestedUrls.push(url.pathname + url.search);
      if (url.pathname === "/api/v1/roasters") {
        return new Response(
          JSON.stringify({
            items: [
              {
                id: "r1",
                name: "Sey Coffee",
                version: 1,
                created_at: "2026-01-01T00:00:00Z",
                updated_at: "2026-01-01T00:00:00Z",
              },
            ],
            page: { next_cursor: null },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/beans") {
        return new Response(
          JSON.stringify({
            items: [
              {
                id: "b1",
                roaster_id: "r1",
                roaster_name: "Sey Coffee",
                name: "Worka Sakaro",
                roast_level: "light",
                roast_style: "filter",
                processing_method: "washed",
                is_blend: false,
                is_decaf: false,
                status: "in_stock",
                roaster_tasting_notes: ["Bergamot", "Peach"],
                origins: [{ country: "Ethiopia", region: "Gedeb" }],
                version: 1,
                created_at: "2026-02-01T00:00:00Z",
                updated_at: "2026-02-01T00:00:00Z",
              },
            ],
            page: { next_cursor: null },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={["/beans"]}>
          <BeansLibraryPage />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByRole("link", { name: "Worka Sakaro" })).toBeInTheDocument();
    expect(screen.getByText("Bergamot · Peach")).toBeInTheDocument();
    expect(screen.getByText("Origin: Ethiopia · Gedeb")).toBeInTheDocument();

    const filtersToggle = screen.getByRole("button", { name: "Filters" });
    expect(filtersToggle).toHaveAttribute("aria-expanded", "false");
    fireEvent.click(filtersToggle);
    expect(filtersToggle).toHaveAttribute("aria-expanded", "true");

    fireEvent.click(screen.getByRole("button", { name: "Light" }));
    fireEvent.click(screen.getByRole("button", { name: "Washed" }));
    fireEvent.click(screen.getByRole("button", { name: "Decaf only" }));
    expect(screen.getByRole("button", { name: "Filters (3)" })).toBeInTheDocument();

    await waitFor(() =>
      expect(
        requestedUrls.some(
          (u) =>
            u.includes("roast_level=light") &&
            u.includes("processing_method=washed") &&
            u.includes("is_decaf=true"),
        ),
      ).toBe(true),
    );
  });
});
