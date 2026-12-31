import { fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import type { Shop } from "../api/client";
import { emptyShopSummary } from "../test/fixtures";
import { ShopCard } from "./ShopCard";

const sampleShop: Shop = {
  id: "shop-1",
  name: "Sey Coffee",
  status: "open",
  stay_format: "extended_stay",
  neighborhood: "Bushwick",
  city: "Brooklyn",
  open_now: true,
  facts: {
    has_wifi: true,
    has_outdoor_seating: false,
    has_indoor_seating: true,
    outlet_access: "plentiful",
    laptop_policy: "welcomed",
    price_tier: 3,
  },
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

describe("ShopCard", () => {
  it("separates Layer 1 facts from Layer 2 ratings and fires onSelect", () => {
    const onSelect = vi.fn();
    render(
      <MemoryRouter>
        <ShopCard
          shop={sampleShop}
          selected
          reviewSummary={{
            ...emptyShopSummary,
            review_count: 3,
            visit_count: 4,
            overall_rating: { low: 0, medium: 1, high: 2 },
            would_return: { negative: 1, positive: 2 },
          }}
          onSelect={onSelect}
        />
      </MemoryRouter>,
    );

    const card = screen.getByRole("article");
    expect(card).toHaveAttribute("aria-current", "true");

    expect(screen.getByRole("link", { name: "Sey Coffee" })).toHaveAttribute(
      "href",
      "/shops/shop-1",
    );
    expect(screen.getByText("Bushwick, Brooklyn")).toBeInTheDocument();
    expect(screen.getByText("Open now")).toBeInTheDocument();

    const facts = screen.getByRole("region", { name: "Facts" });
    expect(within(facts).getByText("Extended Stay")).toBeInTheDocument();
    expect(within(facts).getByText("Wi-Fi")).toBeInTheDocument();
    expect(within(facts).getByText("Indoor seating")).toBeInTheDocument();
    expect(within(facts).getByText("Plentiful outlets")).toBeInTheDocument();
    expect(within(facts).getByText("Laptops welcomed")).toBeInTheDocument();
    expect(within(facts).getByText("$$$")).toBeInTheDocument();
    expect(within(facts).queryByText("Outdoor seating")).not.toBeInTheDocument();

    const ratings = screen.getByRole("contentinfo", { name: "Ratings and reviews" });
    expect(within(ratings).getByText(/3 reviews/)).toBeInTheDocument();
    expect(within(ratings).getByText(/2 would return \/ 1 no/)).toBeInTheDocument();
    expect(within(ratings).getByText(/Good 2 · Med 1 · Bad 0/)).toBeInTheDocument();

    fireEvent.click(card);
    expect(onSelect).toHaveBeenCalledWith(sampleShop);

    onSelect.mockClear();
    fireEvent.keyDown(card, { key: "Enter" });
    expect(onSelect).toHaveBeenCalledWith(sampleShop);

    onSelect.mockClear();
    fireEvent.keyDown(card, { key: " " });
    expect(onSelect).toHaveBeenCalledWith(sampleShop);

    onSelect.mockClear();
    fireEvent.keyDown(screen.getByRole("link", { name: "Sey Coffee" }), { key: "Enter" });
    expect(onSelect).not.toHaveBeenCalled();
  });

  it("shows No ratings yet when review summary is absent", () => {
    render(
      <MemoryRouter>
        <ShopCard
          shop={{
            ...sampleShop,
            open_now: null,
            facts: { has_wifi: false },
          }}
        />
      </MemoryRouter>,
    );

    expect(screen.getByText("Hours not set")).toBeInTheDocument();
    expect(screen.getByText("No Wi-Fi")).toBeInTheDocument();
    expect(screen.getByText("No ratings yet")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Reviews & details" })).toBeInTheDocument();
  });
});
