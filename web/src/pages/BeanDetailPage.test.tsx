import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { User } from "../api/client";
import { BeanDetailPage } from "./BeanDetailPage";

const user: User = {
  id: "u1",
  email: "owner@example.com",
  display_name: "Owner",
  role: "admin",
  created_at: "2026-01-01T00:00:00Z",
};

afterEach(() => {
  vi.restoreAllMocks();
});

describe("BeanDetailPage", () => {
  it("separates Layer 1 facts/bag notes, Layer 3 private note, and Layer 2 reviews (hiding multi-user UI when solo)", async () => {
    const requestedPaths: string[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = new URL(
        typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url,
      );
      requestedPaths.push(url.pathname);
      if (url.pathname === "/api/v1/beans/b1") {
        return new Response(
          JSON.stringify({
            bean: {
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
              roaster_tasting_notes: ["Bergamot", "Jasmine"],
              origins: [{ country: "Ethiopia", region: "Gedeb", elevation_meters_min: 2050, elevation_meters_max: 2150, percentage: 100 }],
              version: 1,
              created_at: "2026-02-01T00:00:00Z",
              updated_at: "2026-02-01T00:00:00Z",
            },
            roaster: {
              id: "r1",
              name: "Sey Coffee",
              version: 1,
              created_at: "2026-02-01T00:00:00Z",
              updated_at: "2026-02-01T00:00:00Z",
            },
            review_summary: { review_count: 1 },
            my_review: null,
            my_note: null,
            photos: [],
            shops: [
              {
                shop_id: "s1",
                bean_id: "b1",
                shop_name: "Dayglow",
                shop_city: "Brooklyn",
                availability: "both",
                bag_size_grams: 250,
                bag_price_cents: 2400,
                currency: "USD",
              },
            ],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/shops") {
        return new Response(JSON.stringify({ items: [], page: { next_cursor: null } }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response("{}", { status: 404 });
    });

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={["/beans/b1"]}>
          <Routes>
            <Route
              path="/beans/:beanId"
              element={<BeanDetailPage currentUser={user} userCount={1} />}
            />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByRole("heading", { name: "Worka Sakaro" })).toBeInTheDocument();
    expect(screen.getByText("Printed on bag · Catalog fact")).toBeInTheDocument();
    expect(screen.getByText("Bergamot")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Dayglow" })).toHaveAttribute("href", "/shops/s1");
    expect(screen.getByRole("heading", { name: "My Private Note" })).toBeInTheDocument();
    expect(screen.queryByText("Community summary")).not.toBeInTheDocument();
    expect(requestedPaths).not.toContain("/api/v1/beans/b1/reviews");
  });
});
