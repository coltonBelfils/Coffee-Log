import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ShopDetailResponse, ShopReview, User } from "../api/client";
import { emptyShopSummary } from "../test/fixtures";
import { ShopDetailPage } from "./ShopDetailPage";

const currentUser: User = {
  id: "u1",
  email: "owner@example.com",
  display_name: "Owner",
  role: "admin",
  created_at: "2026-01-01T00:00:00Z",
};

const baseDetail: ShopDetailResponse = {
  shop: {
    id: "shop-1",
    name: "Coava Coffee",
    status: "open",
    neighborhood: "Central Eastside",
    city: "Portland",
    stay_format: "extended_stay",
    open_now: true,
    timezone: "America/Los_Angeles",
    hours: [{ day_of_week: 1, open_minute: 420, close_minute: 1080 }],
    facts: { has_wifi: true, has_indoor_seating: true },
    offerings: { pour_over: true },
    version: 2,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-02T00:00:00Z",
  },
  review_summary: {
    ...emptyShopSummary,
    review_count: 2,
    visit_count: 4,
    overall_rating: { low: 0, medium: 1, high: 1 },
    coffee_quality: { low: 0, medium: 0, high: 2 },
    would_return: { negative: 0, positive: 2 },
    noise_level: { low: 1, medium: 3, high: 0 },
  },
  my_review: {
    id: "r1",
    shop_id: "shop-1",
    user_id: "u1",
    author_display_name: "Owner",
    visibility: "public",
    overall_rating: 3,
    would_return: true,
    body: "My living verdict.",
    version: 1,
    created_at: "2026-01-03T00:00:00Z",
    updated_at: "2026-01-03T00:00:00Z",
  },
  photos: [
    {
      id: "p1",
      target_type: "shop",
      target_id: "shop-1",
      category: "interior",
      uploaded_by: "u1",
      visibility: "public",
      mime_type: "image/jpeg",
      size_bytes: 10000,
      caption: "Wood bar",
      url: "/api/v1/photos/p1/file",
      thumb_url: "/api/v1/photos/p1/thumb",
      created_at: "2026-01-04T00:00:00Z",
    },
  ],
};

const otherReview: ShopReview = {
  id: "r2",
  shop_id: "shop-1",
  user_id: "u2",
  author_display_name: "Robin",
  visibility: "public",
  overall_rating: 2,
  coffee_quality: 3,
  noise_level: 2,
  body: "Great bamboo bar seating.",
  pros: "Sunny room",
  version: 1,
  created_at: "2026-01-05T00:00:00Z",
  updated_at: "2026-01-05T00:00:00Z",
};

function renderPage(userCount: number) {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={["/shops/shop-1"]}>
        <Routes>
          <Route
            path="/shops/:shopId"
            element={<ShopDetailPage currentUser={currentUser} userCount={userCount} />}
          />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("ShopDetailPage", () => {
  it("hides multi-user comparison chrome and skips /reviews fetch when user_count == 1", async () => {
    const requestedPaths: string[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const rawUrl = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      const url = new URL(rawUrl);
      requestedPaths.push(url.pathname);
      if (url.pathname === "/api/v1/shops/shop-1") {
        return new Response(JSON.stringify(baseDetail), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/shops/shop-1/beans") {
        return new Response(JSON.stringify({ items: [] }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/shops/shop-1/menu-items") {
        return new Response(
          JSON.stringify({ items: [], review_summaries: {}, my_reviews: {} }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/shops/shop-1/visits") {
        return new Response(
          JSON.stringify({ items: [], page: { next_cursor: null } }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    renderPage(1);

    expect(await screen.findByRole("heading", { name: "Coava Coffee" })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "Facts" })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: /Beans carried/ })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: /Menu offerings/ })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: /Photos/ })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "My Private Note" })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "Your review & observations" })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: /Visits/ })).toBeInTheDocument();

    expect(screen.queryByText("Community summary & observations")).not.toBeInTheDocument();
    expect(screen.queryByText("Other reviews")).not.toBeInTheDocument();
    expect(screen.queryByRole("group", { name: "Review visibility" })).not.toBeInTheDocument();
    expect(requestedPaths).not.toContain("/api/v1/shops/shop-1/reviews");
  });

  it("renders community summary and other reviews (excluding caller duplicate) when user_count > 1", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const rawUrl = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      const url = new URL(rawUrl);
      if (url.pathname === "/api/v1/shops/shop-1") {
        return new Response(JSON.stringify(baseDetail), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/shops/shop-1/reviews") {
        return new Response(
          JSON.stringify({
            items: [baseDetail.my_review, otherReview],
            page: { next_cursor: null },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/shops/shop-1/beans") {
        return new Response(JSON.stringify({ items: [] }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/shops/shop-1/menu-items") {
        return new Response(
          JSON.stringify({ items: [], review_summaries: {}, my_reviews: {} }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/shops/shop-1/visits") {
        return new Response(
          JSON.stringify({ items: [], page: { next_cursor: null } }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    renderPage(3);

    expect(await screen.findByText("Community summary & observations")).toBeInTheDocument();
    expect(screen.getByText("2 reviews · 4 visits")).toBeInTheDocument();
    expect(screen.getByText("2 Yes · 0 No")).toBeInTheDocument();
    expect(screen.getByText("Moderate (3 of 4)")).toBeInTheDocument();
    expect(screen.getByRole("group", { name: "Review visibility" })).toBeInTheDocument();

    expect(await screen.findByText("Great bamboo bar seating.")).toBeInTheDocument();
    expect(screen.getByText("Sunny room")).toBeInTheDocument();
    expect(screen.getByText("Robin")).toBeInTheDocument();
    // Caller's review text appears only inside the editable textarea, not duplicated in Other reviews.
    expect(screen.queryAllByText("My living verdict.")).toHaveLength(1);
  });

  it("renders clean 404 state with link back to Explore", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation(async () => {
      return new Response(
        JSON.stringify({
          type: "about:blank",
          title: "Not Found",
          status: 404,
          detail: "shop not found",
        }),
        { status: 404, headers: { "Content-Type": "application/problem+json" } },
      );
    });

    renderPage(1);

    expect(await screen.findByText("Shop not found")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Back to Explore" })).toHaveAttribute("href", "/");
  });
});
