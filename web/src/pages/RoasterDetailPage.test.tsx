import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { User } from "../api/client";
import { RoasterDetailPage } from "./RoasterDetailPage";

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

describe("RoasterDetailPage", () => {
  it("renders roaster facts, beans, photos, and private note", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = new URL(
        typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url,
      );
      if (url.pathname === "/api/v1/roasters/r1") {
        return new Response(
          JSON.stringify({
            roaster: {
              id: "r1",
              name: "La Cabra",
              city: "Aarhus",
              country_code: "DK",
              website_url: "https://lacabra.com",
              version: 1,
              created_at: "2026-02-01T00:00:00Z",
              updated_at: "2026-02-01T00:00:00Z",
            },
            my_note: null,
            photos: [],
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
                name: "Potrerillos",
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
      return new Response("{}", { status: 404 });
    });

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={["/roasters/r1"]}>
          <Routes>
            <Route
              path="/roasters/:roasterId"
              element={<RoasterDetailPage currentUser={user} userCount={1} />}
            />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByRole("heading", { name: "La Cabra" })).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: "Potrerillos" })).toHaveAttribute(
      "href",
      "/beans/b1",
    );
    expect(screen.getByRole("heading", { name: "My Private Note" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Add bean" })).toHaveAttribute(
      "href",
      "/beans/new?roaster_id=r1",
    );
  });
});
