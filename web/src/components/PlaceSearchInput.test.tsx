import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { PlaceCandidate, PlaceDetail } from "../api/client";
import { PlaceSearchInput } from "./PlaceSearchInput";

const nomCandidate: PlaceCandidate = {
  provider: "nominatim",
  external_id: "N42",
  name: "Heart Roasters",
  formatted_address: "2211 E Burnside St, Portland, OR",
  lat: 45.522,
  lng: -122.658,
};

const nomDetail: PlaceDetail = {
  provider: "nominatim",
  external_id: "N42",
  name: "Heart Roasters",
  address_line1: "2211 E Burnside St",
  city: "Portland",
  region: "OR",
  postal_code: "97214",
  country_code: "US",
  lat: 45.522,
  lng: -122.658,
  hours: [],
};

const googleCandidate: PlaceCandidate = {
  provider: "google_places",
  external_id: "ChIJ123",
  name: "Coava Coffee",
  formatted_address: "1300 SE Grand Ave, Portland, OR",
  lat: 45.513,
  lng: -122.661,
};

const googleDetail: PlaceDetail = {
  provider: "google_places",
  external_id: "ChIJ123",
  name: "Coava Coffee",
  address_line1: "1300 SE Grand Ave",
  city: "Portland",
  region: "OR",
  postal_code: "97214",
  country_code: "US",
  lat: 45.513,
  lng: -122.661,
  timezone: "America/Los_Angeles",
  website_url: "https://coavacoffee.com",
  maps_url: "https://maps.google.com/?cid=123",
  hours: [{ day_of_week: 1, open_minute: 420, close_minute: 1020 }],
};

function requestUrl(input: RequestInfo | URL): URL {
  const raw = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
  return new URL(raw);
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("PlaceSearchInput", () => {
  it("searches Nominatim, renders candidates, and imports PlaceDetail on selection", async () => {
    const requested: string[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = requestUrl(input);
      requested.push(url.pathname + url.search);
      if (url.pathname === "/api/v1/places/search") {
        return new Response(JSON.stringify({ items: [nomCandidate] }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/places/nominatim/N42") {
        return new Response(JSON.stringify(nomDetail), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response("{}", { status: 404 });
    });

    const onSelect = vi.fn();
    render(<PlaceSearchInput onSelect={onSelect} biasLat={45.5} biasLng={-122.6} />);

    fireEvent.change(screen.getByLabelText("Search for a place"), {
      target: { value: "Heart Portland" },
    });

    const option = await screen.findByRole("option", { name: /Heart Roasters/ });
    expect(option).toHaveTextContent("2211 E Burnside St, Portland, OR");
    expect(requested.some((p) => p.includes("provider=nominatim") && p.includes("lat=45.5") && p.includes("lng=-122.6"))).toBe(true);

    fireEvent.click(option);

    await waitFor(() => {
      expect(onSelect).toHaveBeenCalledWith(nomDetail);
    });
    expect(await screen.findByRole("status")).toHaveTextContent(
      "Imported Heart Roasters from OpenStreetMap (Nominatim)",
    );
  });

  it("switches to Google Places and imports detail with structured hours", async () => {
    const requested: string[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = requestUrl(input);
      requested.push(url.pathname + url.search);
      if (url.pathname === "/api/v1/places/search") {
        return new Response(JSON.stringify({ items: [googleCandidate] }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname === "/api/v1/places/google_places/ChIJ123") {
        return new Response(JSON.stringify(googleDetail), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response("{}", { status: 404 });
    });

    const onSelect = vi.fn();
    render(<PlaceSearchInput onSelect={onSelect} />);

    fireEvent.click(screen.getByRole("button", { name: "Google Places" }));
    fireEvent.change(screen.getByLabelText("Search for a place"), {
      target: { value: "Coava" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Search" }));

    const option = await screen.findByRole("option", { name: /Coava Coffee/ });
    expect(requested.some((p) => p.includes("provider=google_places"))).toBe(true);

    fireEvent.click(option);

    await waitFor(() => {
      expect(onSelect).toHaveBeenCalledWith(googleDetail);
    });
  });

  it("handles 503 for unconfigured Google Places with Switch to OpenStreetMap fallback", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const url = requestUrl(input);
      if (url.pathname === "/api/v1/places/search" && url.searchParams.get("provider") === "google_places") {
        return new Response(
          JSON.stringify({
            type: "https://coffeelog.local/problems/service-unavailable",
            title: "Service Unavailable",
            status: 503,
            detail: "place provider is not configured: google_places",
          }),
          { status: 503, headers: { "Content-Type": "application/problem+json" } },
        );
      }
      if (url.pathname === "/api/v1/places/search" && url.searchParams.get("provider") === "nominatim") {
        return new Response(JSON.stringify({ items: [nomCandidate] }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response("{}", { status: 404 });
    });

    render(<PlaceSearchInput onSelect={vi.fn()} defaultProvider="google_places" />);

    fireEvent.change(screen.getByLabelText("Search for a place"), {
      target: { value: "Heart" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Search" }));

    expect(
      await screen.findByText(/Google Places is not configured on this server/),
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Switch to OpenStreetMap" }));

    expect(await screen.findByRole("option", { name: /Heart Roasters/ })).toBeInTheDocument();
  });

  it("prevents parent form submit on Enter and skips API calls for queries shorter than 2 characters", async () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(JSON.stringify({ items: [] }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    const onFormSubmit = vi.fn((e: React.FormEvent) => e.preventDefault());

    render(
      <form onSubmit={onFormSubmit}>
        <PlaceSearchInput onSelect={vi.fn()} />
      </form>,
    );

    const input = screen.getByLabelText("Search for a place");
    fireEvent.change(input, { target: { value: "a" } });
    fireEvent.keyDown(input, { key: "Enter" });

    expect(onFormSubmit).not.toHaveBeenCalled();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Enter at least 2 characters to search.",
    );
    expect(fetchSpy).not.toHaveBeenCalled();
  });
});
