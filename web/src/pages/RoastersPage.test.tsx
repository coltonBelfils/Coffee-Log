import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { RoastersPage } from "./RoastersPage";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("RoastersPage", () => {
  it("lists roasters with links to detail pages", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation(async () => {
      return new Response(
        JSON.stringify({
          items: [
            {
              id: "r1",
              name: "Heart Roasters",
              city: "Portland",
              region: "OR",
              country_code: "US",
              version: 1,
              created_at: "2026-02-01T00:00:00Z",
              updated_at: "2026-02-01T00:00:00Z",
            },
          ],
          page: { next_cursor: null },
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      );
    });

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={["/roasters"]}>
          <RoastersPage />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByRole("link", { name: "Heart Roasters" })).toHaveAttribute(
      "href",
      "/roasters/r1",
    );
    expect(screen.getByText("Portland, OR, US")).toBeInTheDocument();
  });
});
