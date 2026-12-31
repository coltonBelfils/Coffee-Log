import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { User } from "../api/client";
import { ShopMenuSection } from "./ShopMenuSection";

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

describe("ShopMenuSection", () => {
  it("expands a menu item to show ADR-0003 rating controls and compact private note", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = new URL(
        typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url,
      );
      if (url.pathname === "/api/v1/shops/shop-1/menu-items") {
        return new Response(
          JSON.stringify({
            items: [
              {
                id: "m1",
                shop_id: "shop-1",
                category: "signature",
                name: "Cardamom Cortado",
                price_cents: 575,
                currency: "USD",
                availability: "seasonal",
                version: 1,
                created_at: "2026-02-01T00:00:00Z",
                updated_at: "2026-02-01T00:00:00Z",
              },
            ],
            review_summaries: {},
            my_reviews: {},
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/menu-items/m1") {
        return new Response(
          JSON.stringify({
            menu_item: {
              id: "m1",
              shop_id: "shop-1",
              category: "signature",
              name: "Cardamom Cortado",
              availability: "seasonal",
              version: 1,
              created_at: "2026-02-01T00:00:00Z",
              updated_at: "2026-02-01T00:00:00Z",
            },
            my_review: null,
            my_note: null,
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/menu-items/m1/reviews/me") {
        return new Response(
          JSON.stringify({
            id: "mr1",
            menu_item_id: "m1",
            user_id: "u1",
            visibility: "public",
            rating: 3,
            would_order_again: true,
            version: 1,
            created_at: "2026-02-01T00:00:00Z",
            updated_at: "2026-02-01T00:00:00Z",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter>
          <ShopMenuSection shopId="shop-1" currentUser={user} isMultiUser={false} />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByText("Cardamom Cortado")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Rate & note" }));

    expect(await screen.findByRole("button", { name: "Good (Must-order)" })).toBeInTheDocument();
    expect(await screen.findByRole("heading", { name: "My Private Note" })).toBeInTheDocument();
    expect(screen.queryByRole("group", { name: "Menu item review visibility" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Good (Must-order)" }));
    fireEvent.click(screen.getByRole("button", { name: "Save item review" }));
    expect(await screen.findByText("Menu item review saved.")).toBeInTheDocument();
  });

  it.each([
    [true, 1],
    [false, 0],
  ])("shows other members' verdicts only when multi-user is %s", async (isMultiUser, expected) => {
    const item = {
      id: "m1",
      shop_id: "shop-1",
      category: "signature",
      name: "Cardamom Cortado",
      availability: "permanent",
      version: 1,
      created_at: "2026-02-01T00:00:00Z",
      updated_at: "2026-02-01T00:00:00Z",
    };
    const review = {
      menu_item_id: "m1",
      visibility: "public",
      version: 1,
      created_at: "2026-02-01T00:00:00Z",
      updated_at: "2026-02-01T00:00:00Z",
    };
    const summary = {
      review_count: 2,
      rating: { low: 0, medium: 0, high: 2 },
      would_order_again: { negative: 0, positive: 1 },
    };
    const responses: Record<string, unknown> = {
      "/api/v1/shops/shop-1/menu-items": {
        items: [item],
        review_summaries: { m1: summary },
        my_reviews: {},
      },
      "/api/v1/menu-items/m1": {
        menu_item: item,
        review_summary: summary,
        my_review: null,
        my_note: null,
      },
      "/api/v1/menu-items/m1/reviews": {
        items: [
          { ...review, id: "r1", user_id: "u1", author_display_name: "Owner", body: "Mine" },
          { ...review, id: "r2", user_id: "u2", author_display_name: "Sam", rating: 3, body: "Get it iced." },
        ],
        page: { next_cursor: null },
      },
    };
    const requested: string[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const path = new URL((input as Request).url).pathname;
      requested.push(path);
      return new Response(JSON.stringify(responses[path] ?? {}), {
        status: path in responses ? 200 : 404,
        headers: { "Content-Type": "application/json" },
      });
    });

    render(
      <QueryClientProvider
        client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
      >
        <MemoryRouter>
          <ShopMenuSection shopId="shop-1" currentUser={user} isMultiUser={isMultiUser} />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByText("Cardamom Cortado")).toBeInTheDocument();
    expect(screen.queryAllByText("Members: Good (Must-order), 2 of 2")).toHaveLength(expected);
    expect(requested).not.toContain("/api/v1/menu-items/m1/reviews");

    fireEvent.click(screen.getByRole("button", { name: "Rate & note" }));
    await screen.findByRole("heading", { name: "My Private Note" });
    if (isMultiUser) {
      expect(await screen.findByText("Get it iced.")).toBeInTheDocument();
      expect(screen.getByText("Sam")).toBeInTheDocument();
      expect(screen.queryByText("Mine")).not.toBeInTheDocument();
    } else {
      expect(requested).not.toContain("/api/v1/menu-items/m1/reviews");
    }
  });
});
