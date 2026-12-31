import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it } from "vitest";
import type { Shop } from "../api/client";
import { ShopFactsSection } from "./ShopFactsSection";

function renderFacts(shop: Shop) {
  return render(
    <MemoryRouter>
      <ShopFactsSection shop={shop} />
    </MemoryRouter>,
  );
}

describe("ShopFactsSection", () => {
  it("renders open status, split/overnight hours, stay_format, address, safe links, amenities, offerings, and equipment", () => {
    const shop: Shop = {
      id: "shop-1",
      name: "Night Owl Espresso",
      brand_group: "Owl Roasters Group",
      status: "open",
      stay_format: "extended_stay",
      address_line1: "123 SE Stark St",
      neighborhood: "Central Eastside",
      city: "Portland",
      region: "OR",
      postal_code: "97214",
      country_code: "US",
      timezone: "America/Los_Angeles",
      website_url: "https://nightowlespresso.example.com",
      instagram_handle: "@nightowlespresso",
      maps_url: "https://maps.example.com/?q=night+owl",
      special_hours_note: "Closed Thanksgiving Day",
      open_now: true,
      hours: [
        { day_of_week: 1, open_minute: 420, close_minute: 660 }, // Mon 7:00 AM - 11:00 AM
        { day_of_week: 1, open_minute: 780, close_minute: 1080 }, // Mon 1:00 PM - 6:00 PM (split)
        { day_of_week: 5, open_minute: 1080, close_minute: 1560 }, // Fri 6:00 PM - 2:00 AM (overnight)
        { day_of_week: 0, open_minute: 0, close_minute: 1440 }, // Sun 24 hours
      ],
      facts: {
        has_indoor_seating: true,
        has_outdoor_seating: false,
        seating_types: ["counter", "tables"],
        has_wifi: true,
        outlet_access: "plentiful",
        laptop_policy: "welcomed",
        has_restroom: true,
        wheelchair_accessible: true,
        dog_friendly: false,
        drive_thru: false,
        walk_up_window: true,
        price_tier: 2,
        payment_methods: ["card", "apple_pay"],
        parking_info: "Street parking",
        transit_info: "Line 15 stop 1 block away",
      },
      offerings: {
        pour_over: true,
        batch_brew: false,
        milk_upcharge: "$0.75",
        tea_options: ["matcha", "hojicha"],
        ignored_empty: "",
        ignored_null: null,
      },
      equipment: {
        espresso_machine: "La Marzocco Linea PB",
        on_site_roaster: true,
      },
      version: 3,
      created_at: "2026-01-01T00:00:00Z",
      updated_at: "2026-01-02T00:00:00Z",
    };

    renderFacts(shop);

    const factsRegion = screen.getByRole("region", { name: "Facts" });
    expect(factsRegion).toBeInTheDocument();
    expect(screen.getByText("Open now")).toBeInTheDocument();
    expect(screen.getByText("America/Los_Angeles")).toBeInTheDocument();
    expect(screen.getByText("7:00 AM – 11:00 AM, 1:00 PM – 6:00 PM")).toBeInTheDocument();
    expect(screen.getByText("6:00 PM – 2:00 AM")).toBeInTheDocument();
    expect(screen.getByText("Open 24 hours")).toBeInTheDocument();
    expect(screen.getByText("Closed Thanksgiving Day")).toBeInTheDocument();

    expect(screen.getByText("Extended Stay")).toBeInTheDocument();
    expect(screen.getByText(/Built to sit and linger/)).toBeInTheDocument();
    expect(screen.getByText("Owl Roasters Group")).toBeInTheDocument();
    expect(screen.getByText("123 SE Stark St")).toBeInTheDocument();
    expect(screen.getByText("Portland, OR 97214, US")).toBeInTheDocument();
    expect(screen.getByText("Neighborhood: Central Eastside")).toBeInTheDocument();

    expect(screen.getByRole("link", { name: "nightowlespresso.example.com" })).toHaveAttribute(
      "href",
      "https://nightowlespresso.example.com/",
    );
    expect(screen.getByRole("link", { name: "@nightowlespresso" })).toHaveAttribute(
      "href",
      "https://instagram.com/nightowlespresso",
    );
    expect(screen.getByRole("link", { name: "Open in maps" })).toHaveAttribute(
      "href",
      "https://maps.example.com/?q=night+owl",
    );

    expect(screen.getByRole("link", { name: "Edit facts" })).toHaveAttribute(
      "href",
      "/shops/shop-1/edit",
    );

    // Objective amenities (Wi-Fi existence, not reliability)
    expect(screen.getByText("Available")).toBeInTheDocument();
    expect(screen.getByText("Plentiful")).toBeInTheDocument();
    expect(screen.getByText("Welcomed")).toBeInTheDocument();
    expect(screen.getByText("Counter, Tables")).toBeInTheDocument();
    expect(screen.getByText("$$")).toBeInTheDocument();
    expect(screen.getByText("Card, Apple pay")).toBeInTheDocument();
    expect(screen.getByText("Street parking")).toBeInTheDocument();
    expect(screen.getByText("Line 15 stop 1 block away")).toBeInTheDocument();

    // Offerings & equipment
    expect(screen.getByText("Pour over")).toBeInTheDocument();
    expect(screen.getByText("Batch brew")).toBeInTheDocument();
    expect(screen.getByText("$0.75")).toBeInTheDocument();
    expect(screen.getByText("matcha, hojicha")).toBeInTheDocument();
    expect(screen.getByText("La Marzocco Linea PB")).toBeInTheDocument();
    expect(screen.getByText("On site roaster")).toBeInTheDocument();

    // Strict Layer 1 separation: no vibe tags or subjective observations inside Facts
    expect(screen.queryByText(/vibe/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/noise/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/wi-fi reliability/i)).not.toBeInTheDocument();
  });

  it("refuses unsafe javascript: URLs and renders calm empty hints", () => {
    const shop: Shop = {
      id: "shop-2",
      name: "Minimal Stand",
      status: "open",
      website_url: "javascript:alert(1)",
      maps_url: "data:text/html,<script>alert(1)</script>",
      version: 1,
      created_at: "2026-01-01T00:00:00Z",
      updated_at: "2026-01-01T00:00:00Z",
    };

    renderFacts(shop);

    expect(screen.getByText("No operating hours recorded yet.")).toBeInTheDocument();
    expect(screen.getByText("No address or links recorded yet.")).toBeInTheDocument();
    expect(screen.getByText("No amenities or offerings recorded yet.")).toBeInTheDocument();
    expect(screen.queryByText("Website")).not.toBeInTheDocument();
    expect(screen.queryByText("Map link")).not.toBeInTheDocument();
  });
});
