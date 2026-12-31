import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { VisitsDiaryPage } from "./VisitsDiaryPage";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("VisitsDiaryPage", () => {
  it("renders cross-shop visits with links back to shops and observation chips", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = new URL(
        typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url,
      );
      if (url.pathname === "/api/v1/auth/status") {
        return new Response(
          JSON.stringify({
            needs_bootstrap: false,
            invite_only: true,
            user_count: 1,
            passkeys_enabled: false,
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/visits") {
        return new Response(
          JSON.stringify({
            items: [
              {
                id: "v1",
                shop_id: "s1",
                shop_name: "Coava Coffee",
                shop_timezone: "America/Los_Angeles",
                user_id: "u1",
                visited_at: "2026-02-01T17:00:00Z",
                stay_duration: "extended",
                what_ordered: "Kalita Wave",
                noise_level: 2,
                visibility: "public",
                created_at: "2026-02-01T17:00:00Z",
                updated_at: "2026-02-01T17:00:00Z",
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
        <MemoryRouter initialEntries={["/visits"]}>
          <VisitsDiaryPage />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByRole("link", { name: "Coava Coffee" })).toHaveAttribute(
      "href",
      "/shops/s1",
    );
    expect(screen.getByText("Extended stay")).toBeInTheDocument();
    expect(screen.getByText("Noise: Moderate")).toBeInTheDocument();
    expect(screen.getByText("Ordered: Kalita Wave")).toBeInTheDocument();
  });
});
