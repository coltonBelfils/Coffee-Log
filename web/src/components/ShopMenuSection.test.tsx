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
});
