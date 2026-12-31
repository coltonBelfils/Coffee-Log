import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { User } from "../api/client";
import { ShopVisitsSection } from "./ShopVisitsSection";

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

describe("ShopVisitsSection", () => {
  it("logs a timestamped visit check-in with observations and hides visibility when solo", async () => {
    let created = false;
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = new URL(
        typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url,
      );
      const method = input instanceof Request ? input.method : "GET";
      if (url.pathname === "/api/v1/shops/shop-1/visits" && method === "GET") {
        return new Response(
          JSON.stringify({
            items: created
              ? [
                  {
                    id: "v1",
                    shop_id: "shop-1",
                    user_id: "u1",
                    visited_at: "2026-02-01T15:30:00Z",
                    stay_duration: "extended",
                    what_ordered: "Cortado",
                    noise_level: 1,
                    visibility: "public",
                    created_at: "2026-02-01T15:30:00Z",
                    updated_at: "2026-02-01T15:30:00Z",
                  },
                ]
              : [],
            page: { next_cursor: null },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/shops/shop-1/visits" && method === "POST") {
        created = true;
        return new Response(
          JSON.stringify({
            id: "v1",
            shop_id: "shop-1",
            user_id: "u1",
            visited_at: "2026-02-01T15:30:00Z",
            stay_duration: "extended",
            what_ordered: "Cortado",
            noise_level: 1,
            visibility: "public",
            created_at: "2026-02-01T15:30:00Z",
            updated_at: "2026-02-01T15:30:00Z",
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
          <ShopVisitsSection
            shopId="shop-1"
            shopTimezone="America/Los_Angeles"
            currentUser={user}
            isMultiUser={false}
          />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByText(/No visits logged yet/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Log visit" }));
    expect(screen.queryByRole("group", { name: "Visit visibility" })).not.toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("What you ordered (optional)"), {
      target: { value: "Cortado" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Extended stay" }));
    fireEvent.click(screen.getByRole("button", { name: "Quiet" }));
    fireEvent.click(screen.getByRole("button", { name: "Save visit" }));

    expect(await screen.findByText("Visit logged.")).toBeInTheDocument();
    expect(await screen.findByText("Noise: Quiet")).toBeInTheDocument();
  });

  it.each([
    [true, 1],
    [false, 0],
  ])("names who made each visit only when multi-user is %s", async (isMultiUser, expected) => {
    const visit = {
      shop_id: "shop-1",
      visited_at: "2026-02-01T15:30:00Z",
      visibility: "public",
      created_at: "2026-02-01T15:30:00Z",
      updated_at: "2026-02-01T15:30:00Z",
    };
    vi.spyOn(globalThis, "fetch").mockImplementation(
      async () =>
        new Response(
          JSON.stringify({
            items: [
              { ...visit, id: "v1", user_id: "u1", author_display_name: "Owner", what_ordered: "Cortado" },
              { ...visit, id: "v2", user_id: "u2", author_display_name: "Sam", what_ordered: "Mocha" },
            ],
            page: { next_cursor: null },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
    );
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter>
          <ShopVisitsSection shopId="shop-1" currentUser={user} isMultiUser={isMultiUser} />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByText("Ordered: Mocha")).toBeInTheDocument();
    expect(screen.queryAllByText("Sam")).toHaveLength(expected);
    expect(screen.queryAllByText("You")).toHaveLength(expected);
  });
});
