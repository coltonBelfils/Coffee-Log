import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { PlaceCandidate, PlaceDetail, Shop, ShopDetailResponse } from "../api/client";
import { ShopFormPage } from "./ShopFormPage";

function requestUrl(input: RequestInfo | URL): URL {
  const raw = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
  return new URL(raw);
}

async function readRequestBody(input: RequestInfo | URL, init?: RequestInit): Promise<Record<string, unknown>> {
  if (typeof init?.body === "string") {
    return JSON.parse(init.body) as Record<string, unknown>;
  }
  if (input instanceof Request) {
    return (await input.clone().json()) as Record<string, unknown>;
  }
  return {};
}

function getMethod(input: RequestInfo | URL, init?: RequestInit): string {
  if (init?.method) {
    return init.method.toUpperCase();
  }
  if (input instanceof Request) {
    return input.method.toUpperCase();
  }
  return "GET";
}

function renderForm(initialPath: string) {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[initialPath]}>
        <Routes>
          <Route path="/shops/new" element={<ShopFormPage mode="create" />} />
          <Route path="/shops/:shopId/edit" element={<ShopFormPage mode="edit" />} />
          <Route path="/shops/:shopId" element={<div>Shop detail route</div>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

const existingShopV2: Shop = {
  id: "shop-1",
  name: "Coava Coffee",
  status: "open",
  stay_format: "extended_stay",
  address_line1: "1300 SE Grand Ave",
  city: "Portland",
  region: "OR",
  timezone: "America/Los_Angeles",
  hours: [{ day_of_week: 1, open_minute: 420, close_minute: 1020 }],
  facts: {
    has_wifi: true,
    has_indoor_seating: true,
    seating_types: ["counter", "custom_bench"],
    payment_methods: ["card", "venmo"],
  },
  offerings: {
    pour_over: true,
    batch_brew: false,
    tea_options: ["matcha"],
  },
  equipment: {
    espresso_machine: "La Marzocco Linea PB",
    grinder_model: "EK43",
  },
  version: 2,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-02T00:00:00Z",
};

const existingDetailV2: ShopDetailResponse = {
  shop: existingShopV2,
  review_summary: {
    review_count: 0,
    visit_count: 0,
    overall_rating: { low: 0, medium: 0, high: 0 },
    coffee_quality: { low: 0, medium: 0, high: 0 },
    would_return: { negative: 0, positive: 0 },
  },
  photos: [],
};

afterEach(() => {
  vi.restoreAllMocks();
});

describe("ShopFormPage", () => {
  it("creates a shop imported from Google Places, saves hours with v1, and avoids vibe/subjective inputs", async () => {
    const candidate: PlaceCandidate = {
      provider: "google_places",
      external_id: "ChIJ-new",
      name: "Heart Coffee",
      formatted_address: "2211 E Burnside St, Portland, OR",
      lat: 45.522,
      lng: -122.658,
    };
    const detail: PlaceDetail = {
      provider: "google_places",
      external_id: "ChIJ-new",
      name: "Heart Coffee",
      address_line1: "2211 E Burnside St",
      city: "Portland",
      region: "OR",
      postal_code: "97214",
      country_code: "US",
      lat: 45.522,
      lng: -122.658,
      timezone: "America/Los_Angeles",
      website_url: "https://heartroasters.com",
      maps_url: "https://maps.google.com/?cid=99",
      hours: [{ day_of_week: 1, open_minute: 420, close_minute: 1080 }],
    };

    let postBody: Record<string, unknown> | null = null;
    let putHoursBody: Record<string, unknown> | null = null;

    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = requestUrl(input);
      const method = getMethod(input, init);

      if (url.pathname === "/api/v1/places/search") {
        return new Response(JSON.stringify({ items: [candidate] }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/places/google_places/ChIJ-new") {
        return new Response(JSON.stringify(detail), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/shops" && method === "POST") {
        postBody = await readRequestBody(input, init);
        const created: Shop = {
          id: "shop-new",
          name: "Heart Coffee",
          status: "open",
          version: 1,
          created_at: "2026-01-01T00:00:00Z",
          updated_at: "2026-01-01T00:00:00Z",
        };
        return new Response(JSON.stringify(created), {
          status: 201,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/shops/shop-new/hours" && method === "PUT") {
        putHoursBody = await readRequestBody(input, init);
        return new Response(
          JSON.stringify({
            intervals: detail.hours,
            open_now: true,
            version: 2,
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    renderForm("/shops/new");

    // ADR-0002: no vibe tag inputs or subjective observation controls on canonical shop form.
    expect(screen.queryByLabelText(/vibe/i)).not.toBeInTheDocument();
    expect(screen.queryByRole("group", { name: /vibe/i })).not.toBeInTheDocument();
    expect(screen.queryByText(/noise level/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/wifi reliability/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/crowdedness/i)).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Google Places" }));
    fireEvent.change(screen.getByLabelText("Search for a place"), {
      target: { value: "Heart" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Search" }));
    fireEvent.click(await screen.findByRole("option", { name: /Heart Coffee/ }));

    expect(await screen.findByText(/including weekly operating hours/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Shop name/i)).toHaveValue("Heart Coffee");
    expect(screen.getByLabelText("Address line 1")).toHaveValue("2211 E Burnside St");

    // Set stay_format and tri-state objective facts.
    fireEvent.click(screen.getByRole("button", { name: /Extended Stay/ }));
    fireEvent.click(within(screen.getByRole("group", { name: "Wi-Fi available" })).getByRole("button", { name: "Yes" }));
    fireEvent.click(within(screen.getByRole("group", { name: "Drive-thru" })).getByRole("button", { name: "No" }));

    fireEvent.click(screen.getByRole("button", { name: "Create shop" }));

    expect(await screen.findByText("Shop detail route")).toBeInTheDocument();
    expect(postBody).toMatchObject({
      name: "Heart Coffee",
      status: "open",
      stay_format: "extended_stay",
      address_line1: "2211 E Burnside St",
      city: "Portland",
      timezone: "America/Los_Angeles",
      facts: {
        has_wifi: true,
        drive_thru: false,
        has_indoor_seating: null,
        has_outdoor_seating: null,
      },
    });
    expect(putHoursBody).toEqual({
      intervals: [{ day_of_week: 1, open_minute: 420, close_minute: 1080 }],
      special_hours_note: null,
      version: 1,
    });
  });

  it("guards against duplicate shop creation if saving hours fails after POST /shops succeeds", async () => {
    let postCount = 0;
    let putCount = 0;

    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = requestUrl(input);
      const method = getMethod(input, init);
      if (url.pathname === "/api/v1/shops" && method === "POST") {
        postCount += 1;
        return new Response(
          JSON.stringify({
            id: "shop-partial",
            name: "Partial Shop",
            status: "open",
            version: 1,
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-01-01T00:00:00Z",
          }),
          { status: 201, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/shops/shop-partial/hours" && method === "PUT") {
        putCount += 1;
        if (putCount === 1) {
          return new Response(
            JSON.stringify({
              type: "about:blank",
              title: "Internal Server Error",
              status: 500,
              detail: "temporary failure",
            }),
            { status: 500, headers: { "Content-Type": "application/problem+json" } },
          );
        }
        return new Response(
          JSON.stringify({ intervals: [], open_now: null, version: 2 }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    renderForm("/shops/new");

    fireEvent.change(screen.getByLabelText(/Shop name/i), {
      target: { value: "Partial Shop" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Mon–Fri 7 AM–5 PM" }));
    fireEvent.click(screen.getByRole("button", { name: "Create shop" }));

    expect(await screen.findByText(/was created, but saving operating hours failed/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "View created shop" })).toHaveAttribute(
      "href",
      "/shops/shop-partial",
    );
    expect(postCount).toBe(1);
    expect(putCount).toBe(1);

    fireEvent.click(screen.getByRole("button", { name: "Retry saving hours" }));
    expect(await screen.findByText("Shop detail route")).toBeInTheDocument();
    expect(postCount).toBe(1);
    expect(putCount).toBe(2);
  });

  it("edits facts and overnight hours while preserving extra keys and bumping version for PUT /hours", async () => {
    let patchBody: Record<string, unknown> | null = null;
    let putHoursBody: Record<string, unknown> | null = null;

    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = requestUrl(input);
      const method = getMethod(input, init);
      if (url.pathname === "/api/v1/shops/shop-1" && method === "GET") {
        return new Response(JSON.stringify(existingDetailV2), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/shops/shop-1" && method === "PATCH") {
        patchBody = await readRequestBody(input, init);
        return new Response(
          JSON.stringify({ ...existingShopV2, name: "Coava Flagship", version: 3 }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname === "/api/v1/shops/shop-1/hours" && method === "PUT") {
        putHoursBody = await readRequestBody(input, init);
        return new Response(
          JSON.stringify({ intervals: [], open_now: true, version: 4 }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    renderForm("/shops/shop-1/edit");

    const nameInput = await screen.findByLabelText(/Shop name/i);
    expect(nameInput).toHaveValue("Coava Coffee");
    fireEvent.change(nameInput, { target: { value: "Coava Flagship" } });

    // Friday is index 3 among currently closed days (Tue=0, Wed=1, Thu=2, Fri=3).
    const addButtons = screen.getAllByRole("button", { name: "+ Add hours" });
    fireEvent.click(addButtons[3]!);
    fireEvent.change(screen.getByLabelText("Friday shift 1 open time"), {
      target: { value: "18:00" },
    });
    fireEvent.change(screen.getByLabelText("Friday shift 1 close time"), {
      target: { value: "02:00" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Friday shift 1 closes next day" }));

    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

    expect(await screen.findByText("Shop detail route")).toBeInTheDocument();
    expect(patchBody).toMatchObject({
      version: 2,
      name: "Coava Flagship",
      facts: {
        seating_types: ["counter", "custom_bench"],
        payment_methods: ["card", "venmo"],
      },
      offerings: {
        pour_over: true,
        batch_brew: false,
        tea_options: ["matcha"],
      },
      equipment: {
        espresso_machine: "La Marzocco Linea PB",
        grinder_model: "EK43",
      },
    });
    expect(putHoursBody).toEqual({
      intervals: [
        { day_of_week: 1, open_minute: 420, close_minute: 1020 },
        { day_of_week: 5, open_minute: 1080, close_minute: 1560 },
      ],
      special_hours_note: null,
      version: 3,
    });
  });

  it("handles 409 conflict by preserving draft and retrying with latest server version", async () => {
    let getCount = 0;
    const patchVersions: number[] = [];

    const latestV4: ShopDetailResponse = {
      ...existingDetailV2,
      shop: { ...existingShopV2, name: "Coava (Remote Edit)", version: 4 },
    };

    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = requestUrl(input);
      const method = getMethod(input, init);
      if (url.pathname === "/api/v1/shops/shop-1" && method === "GET") {
        getCount += 1;
        return new Response(JSON.stringify(getCount === 1 ? existingDetailV2 : latestV4), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/shops/shop-1" && method === "PATCH") {
        const body = await readRequestBody(input, init);
        patchVersions.push(body.version as number);
        if (patchVersions.length === 1) {
          return new Response(
            JSON.stringify({
              type: "https://coffeelog.local/problems/conflict",
              title: "Conflict",
              status: 409,
              detail: "shop version conflict; reload and retry",
            }),
            { status: 409, headers: { "Content-Type": "application/problem+json" } },
          );
        }
        return new Response(
          JSON.stringify({ ...latestV4.shop, name: body.name, version: 5 }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    renderForm("/shops/shop-1/edit");

    const nameInput = await screen.findByLabelText(/Shop name/i);
    fireEvent.change(nameInput, { target: { value: "My Local Draft" } });
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

    expect(await screen.findByText("Version conflict detected")).toBeInTheDocument();
    // Draft must NOT be wiped by the background refetch!
    expect(screen.getByLabelText(/Shop name/i)).toHaveValue("My Local Draft");

    const retryBtn = await screen.findByRole("button", {
      name: "Retry saving my edits (v4)",
    });
    fireEvent.click(retryBtn);

    expect(await screen.findByText("Shop detail route")).toBeInTheDocument();
    expect(patchVersions).toEqual([2, 4]);
  });

  it("reloads latest server values when user chooses Reload latest version after 409", async () => {
    let getCount = 0;
    const latestV4: ShopDetailResponse = {
      ...existingDetailV2,
      shop: { ...existingShopV2, name: "Server Version 4", version: 4 },
    };

    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = requestUrl(input);
      const method = getMethod(input, init);
      if (url.pathname === "/api/v1/shops/shop-1" && method === "GET") {
        getCount += 1;
        return new Response(JSON.stringify(getCount === 1 ? existingDetailV2 : latestV4), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/shops/shop-1" && method === "PATCH") {
        return new Response(
          JSON.stringify({
            type: "https://coffeelog.local/problems/conflict",
            title: "Conflict",
            status: 409,
            detail: "shop version conflict; reload and retry",
          }),
          { status: 409, headers: { "Content-Type": "application/problem+json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    renderForm("/shops/shop-1/edit");

    const nameInput = await screen.findByLabelText(/Shop name/i);
    fireEvent.change(nameInput, { target: { value: "Stale Local Edit" } });
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

    await screen.findByRole("button", { name: "Retry saving my edits (v4)" });
    fireEvent.click(screen.getByRole("button", { name: "Reload latest version" }));

    await waitFor(() => {
      expect(screen.getByLabelText(/Shop name/i)).toHaveValue("Server Version 4");
    });
    expect(screen.queryByText("Version conflict detected")).not.toBeInTheDocument();
  });

  it("renders inline server 422 field errors", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = requestUrl(input);
      const method = getMethod(input, init);
      if (url.pathname === "/api/v1/shops" && method === "POST") {
        return new Response(
          JSON.stringify({
            type: "https://coffeelog.local/problems/validation",
            title: "Validation Failed",
            status: 422,
            detail: "validation failed: name (already rejected)",
            errors: [{ field: "name", message: "must be unique" }],
          }),
          { status: 422, headers: { "Content-Type": "application/problem+json" } },
        );
      }
      return new Response("{}", { status: 404 });
    });

    renderForm("/shops/new");

    fireEvent.change(screen.getByLabelText(/Shop name/i), {
      target: { value: "Bad Shop" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Create shop" }));

    expect(await screen.findByText("must be unique")).toBeInTheDocument();
  });
});
