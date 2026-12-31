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

  it("credits other members' reviews when there is more than one member", async () => {
    const stamps = { created_at: "2026-02-01T00:00:00Z", updated_at: "2026-02-01T00:00:00Z" };
    const responses: Record<string, unknown> = {
      "/api/v1/beans/b1": {
        bean: {
          id: "b1",
          roaster_id: "r1",
          name: "Worka Sakaro",
          is_blend: false,
          is_decaf: false,
          status: "in_stock",
          version: 1,
          ...stamps,
        },
        review_summary: { review_count: 1, overall_rating: { low: 0, medium: 0, high: 1 } },
        my_review: null,
        my_note: null,
      },
      "/api/v1/beans/b1/reviews": {
        items: [
          {
            id: "br1",
            bean_id: "b1",
            user_id: "u2",
            author_display_name: "Sam",
            visibility: "public",
            body: "Best at 94C.",
            version: 1,
            ...stamps,
          },
        ],
        page: { next_cursor: null },
      },
    };
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const path = new URL((input as Request).url).pathname;
      return new Response(JSON.stringify(responses[path] ?? {}), {
        status: path in responses ? 200 : 404,
        headers: { "Content-Type": "application/json" },
      });
    });

    render(
      <QueryClientProvider
        client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
      >
        <MemoryRouter initialEntries={["/beans/b1"]}>
          <Routes>
            <Route
              path="/beans/:beanId"
              element={<BeanDetailPage currentUser={user} userCount={2} />}
            />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByText("Best at 94C.")).toBeInTheDocument();
    expect(screen.getByText("Sam")).toBeInTheDocument();
    expect(screen.getByText("Good (1 of 1)")).toBeInTheDocument();
  });
});
