import { describe, expect, it } from "vitest";
import { diffSnapshots } from "./revisionDiff";

const shop = {
  id: "s1",
  name: "Onyx",
  status: "open",
  stay_format: null,
  lat: null,
  lng: null,
  roaster_id: null,
  hours: [],
  facts: { has_wifi: null, seating_types: [], price_tier: null },
  offerings: {},
  open_now: null,
  version: 1,
  updated_at: "2026-01-01T00:00:00Z",
};

describe("diffSnapshots", () => {
  it("ignores bookkeeping fields and values that did not change", () => {
    expect(
      diffSnapshots(shop, { ...shop, version: 2, updated_at: "2026-02-01T00:00:00Z", open_now: true }),
    ).toEqual([]);
  });

  it("names fields and enum values the way the app does", () => {
    expect(
      diffSnapshots(shop, { ...shop, name: "Onyx Lab", status: "temporarily_closed", stay_format: "quick_stop" }),
    ).toEqual([
      { key: "name", label: "Name", from: "Onyx", to: "Onyx Lab" },
      { key: "status", label: "Status", from: "Open", to: "Temporarily closed" },
      { key: "stay_format", label: "Stay format", from: null, to: "Quick Stop" },
    ]);
  });

  it("reports nested facts one by one", () => {
    const after = {
      ...shop,
      facts: { has_wifi: true, seating_types: ["bar", "patio"], price_tier: 2 },
      offerings: { pour_over: true },
    };
    expect(diffSnapshots(shop, after)).toEqual([
      { key: "facts.has_wifi", label: "Wi-Fi", from: null, to: "Yes" },
      { key: "facts.seating_types", label: "Seating types", from: null, to: "Bar, Patio" },
      { key: "facts.price_tier", label: "Price tier", from: null, to: "$$" },
      { key: "offerings.pour_over", label: "Pour-over", from: null, to: "Yes" },
    ]);
  });

  it("compares opening hours day by day", () => {
    const before = { ...shop, hours: [{ day_of_week: 1, open_minute: 420, close_minute: 900 }] };
    const after = { ...shop, hours: [{ day_of_week: 1, open_minute: 480, close_minute: 900 }] };
    const changes = diffSnapshots(before, after);
    expect(changes).toHaveLength(1);
    expect(changes[0]).toMatchObject({ key: "hours.1", label: "Monday hours" });
    expect(changes[0]?.from).toMatch(/7:00/);
    expect(changes[0]?.to).toMatch(/8:00/);
  });

  it("shows a price in its currency rather than as cents", () => {
    const changes = diffSnapshots(
      { price_cents: 575, currency: "USD" },
      { price_cents: 600, currency: "USD" },
    );
    expect(changes).toHaveLength(1);
    expect(changes[0]?.label).toBe("Price");
    expect(changes[0]?.from).toContain("5.75");
    expect(changes[0]?.to).toContain("6.00");
  });

  it("uses names for linked records and never prints a bare id", () => {
    expect(
      diffSnapshots({ bean_id: null, bean_name: null }, { bean_id: "b1", bean_name: "Geometry" }),
    ).toEqual([{ key: "bean_name", label: "Bean", from: null, to: "Geometry" }]);

    const linked = diffSnapshots(shop, { ...shop, roaster_id: "0190-roaster" });
    expect(linked).toEqual([{ key: "roaster_id", label: "Roaster", from: null, to: "Linked" }]);
    const swapped = diffSnapshots({ roaster_id: "a" }, { roaster_id: "b" });
    expect(swapped).toEqual([
      { key: "roaster_id", label: "Roaster", from: "Previous roaster", to: "Different roaster" },
    ]);
  });

  it("describes bean origins", () => {
    const changes = diffSnapshots(
      { origins: [] },
      { origins: [{ country: "Ethiopia", region: "Gedeb", percentage: 60 }, { country: "Kenya" }] },
    );
    expect(changes).toEqual([
      { key: "origins", label: "Origins", from: null, to: "Ethiopia, Gedeb (60%); Kenya" },
    ]);
  });

  it("falls back to a readable label for fields it does not know", () => {
    expect(diffSnapshots({}, { roast_date_hint: "Fridays" })).toEqual([
      { key: "roast_date_hint", label: "Roast date hint", from: null, to: "Fridays" },
    ]);
  });
});
