import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Shop } from "../api/client";
import { ThemeProvider } from "../state/theme";

const mapMocks = vi.hoisted(() => {
  const mapInstance = {
    addControl: vi.fn(),
    setStyle: vi.fn(),
    resize: vi.fn(),
    flyTo: vi.fn(),
    fitBounds: vi.fn(),
    easeTo: vi.fn(),
    remove: vi.fn(),
  };
  const markerInstances: Array<{
    el: HTMLElement;
    setLngLat: ReturnType<typeof vi.fn>;
    addTo: ReturnType<typeof vi.fn>;
    remove: ReturnType<typeof vi.fn>;
  }> = [];
  const boundsInstance = {
    extend: vi.fn(),
  };
  const MapMock = vi.fn(() => mapInstance);
  const NavigationControlMock = vi.fn();
  const MarkerMock = vi.fn((opts: { element: HTMLElement }) => {
    const inst = {
      el: opts.element,
      setLngLat: vi.fn().mockReturnThis(),
      addTo: vi.fn().mockReturnThis(),
      remove: vi.fn(),
    };
    markerInstances.push(inst);
    return inst;
  });
  const LngLatBoundsMock = vi.fn(() => boundsInstance);
  // Called once, when ShopMap is imported.
  const workerUrls: string[] = [];
  const setWorkerUrl = (url: string) => void workerUrls.push(url);
  return {
    workerUrls,
    setWorkerUrl,
    mapInstance,
    markerInstances,
    boundsInstance,
    MapMock,
    NavigationControlMock,
    MarkerMock,
    LngLatBoundsMock,
  };
});

vi.mock("maplibre-gl", () => ({
  Map: mapMocks.MapMock,
  NavigationControl: mapMocks.NavigationControlMock,
  Marker: mapMocks.MarkerMock,
  LngLatBounds: mapMocks.LngLatBoundsMock,
  setWorkerUrl: mapMocks.setWorkerUrl,
}));

vi.mock("maplibre-gl/dist/maplibre-gl.css", () => ({}));

import { ShopMap } from "./ShopMap";

const mappedShopA: Shop = {
  id: "s1",
  name: "Abraco",
  status: "open",
  city: "New York",
  stay_format: "quick_stop",
  open_now: true,
  lat: 40.727,
  lng: -73.986,
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

const mappedShopB: Shop = {
  id: "s2",
  name: "Dayglow",
  status: "open",
  city: "Brooklyn",
  lat: 40.706,
  lng: -73.922,
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

const unmappedShop: Shop = {
  id: "s3",
  name: "Roastery Pop-Up",
  status: "open",
  city: "Queens",
  lat: null,
  lng: null,
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

afterEach(() => {
  mapMocks.markerInstances.length = 0;
  vi.clearAllMocks();
  vi.restoreAllMocks();
  window.localStorage.clear();
});

describe("ShopMap", () => {
  it("tells MapLibre where the build puts its worker, which it can't work out from a bundle", () => {
    expect(mapMocks.workerUrls).toEqual([expect.stringContaining("maplibre-gl-worker")]);
  });

  it("renders accessible fallback without throwing when WebGL is unavailable", () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
    const onSelect = vi.fn();

    render(
      <MemoryRouter>
        <ThemeProvider>
          <ShopMap shops={[mappedShopA, unmappedShop]} selectedShopId={null} onSelectShop={onSelect} />
        </ThemeProvider>
      </MemoryRouter>,
    );

    expect(screen.getByRole("region", { name: "Coffee shops map" })).toBeInTheDocument();
    expect(screen.getByText("Interactive map requires WebGL")).toBeInTheDocument();
    expect(screen.getByText(/1 shop has map coordinates\./)).toBeInTheDocument();
    expect(screen.getByText(/1 without coordinates\./)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Abraco" }));
    expect(onSelect).toHaveBeenCalledWith(mappedShopA);
  });

  it("initializes MapLibre, applies theme style, adds markers, and selects shops", () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({} as RenderingContext);
    window.localStorage.setItem("coffeelog.theme", "dark");
    const onSelect = vi.fn();

    render(
      <MemoryRouter>
        <ThemeProvider>
          <ShopMap
            shops={[mappedShopA, mappedShopB, unmappedShop]}
            selectedShopId="s1"
            onSelectShop={onSelect}
          />
        </ThemeProvider>
      </MemoryRouter>,
    );

    expect(mapMocks.MapMock).toHaveBeenCalledWith(
      expect.objectContaining({
        style: expect.stringContaining("/styles/dark"),
      }),
    );
    expect(mapMocks.NavigationControlMock).toHaveBeenCalled();
    expect(mapMocks.MarkerMock).toHaveBeenCalledTimes(2);
    expect(mapMocks.mapInstance.fitBounds).toHaveBeenCalled();
    expect(screen.getByText("1 without coordinates")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open shop" })).toHaveAttribute("href", "/shops/s1");

    const markerButton = mapMocks.markerInstances[1]!.el;
    fireEvent.click(markerButton);
    expect(onSelect).toHaveBeenCalledWith(mappedShopB);
  });
});
