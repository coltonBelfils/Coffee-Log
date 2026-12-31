import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ShopBeansSection } from "./ShopBeansSection";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("ShopBeansSection", () => {
  it("lists linked beans and links a new bean to the shop", async () => {
    let linked = false;
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = new URL(
        typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url,
      );
      const method = input instanceof Request ? input.method : "GET";

      if (url.pathname === "/api/v1/shops/shop-1/beans" && method === "GET") {
        return new Response(
          JSON.stringify({
            items: linked
              ? [
                  {
                    shop_id: "shop-1",
                    bean_id: "b1",
                    availability: "both",
                    bag_size_grams: 250,
                    bag_price_cents: 2400,
                    currency: "USD",
                    bean: {
                      id: "b1",
                      roaster_id: "r1",
                      roaster_name: "Sey Coffee",
                      name: "Worka Sakaro",
                      is_blend: false,
                      is_decaf: false,
                      status: "in_stock",
                      roaster_tasting_notes: ["Bergamot"],
                      version: 1,
                      created_at: "2026-02-01T00:00:00Z",
                      updated_at: "2026-02-01T00:00:00Z",
                    },
                  },
                ]
              : [],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/beans" && method === "GET") {
        return new Response(
          JSON.stringify({
            items: [
              {
                id: "b1",
                roaster_id: "r1",
                roaster_name: "Sey Coffee",
                name: "Worka Sakaro",
                is_blend: false,
                is_decaf: false,
                status: "in_stock",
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
      if (url.pathname === "/api/v1/shops/shop-1/beans" && method === "POST") {
        linked = true;
        return new Response(
          JSON.stringify({
            shop_id: "shop-1",
            bean_id: "b1",
            availability: "both",
            bag_size_grams: 250,
            bag_price_cents: 2400,
            currency: "USD",
          }),
          { status: 201, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter>
          <ShopBeansSection shopId="shop-1" />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByText(/No beans linked yet/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Link a bean" }));

    const select = await screen.findByLabelText("Bean");
    await screen.findByRole("option", { name: "Worka Sakaro — Sey Coffee" });
    fireEvent.change(select, { target: { value: "b1" } });
    fireEvent.change(screen.getByLabelText("Availability"), { target: { value: "both" } });
    fireEvent.click(screen.getByRole("button", { name: "Save bean link" }));

    expect(await screen.findByText("Bean linked to shop.")).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: "Worka Sakaro" })).toHaveAttribute(
      "href",
      "/beans/b1",
    );
  });
});
