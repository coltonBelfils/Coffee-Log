import { useEffect, useMemo, useRef } from "react";
import { Link } from "react-router-dom";
import * as maplibregl from "maplibre-gl";
import "maplibre-gl/dist/maplibre-gl.css";
import maplibreWorkerUrl from "maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url";
import type { Shop } from "../api/client";
import { resolveMapStyle } from "../config/map";
import { formatOpenStatus, formatShopLocation, STAY_FORMAT_LABELS } from "../state/shops";
import { useTheme } from "../state/theme";
import "../pages/ExplorePage.css";

// MapLibre looks for its worker next to its own file, which isn't there once Vite has bundled it.
maplibregl.setWorkerUrl(maplibreWorkerUrl);

export interface ShopMapProps {
  shops: Shop[];
  selectedShopId: string | null;
  onSelectShop: (shop: Shop | null) => void;
  visible?: boolean;
}

const DEFAULT_CENTER: [number, number] = [-98.5795, 39.8283];
const DEFAULT_ZOOM = 3;

export function isWebGLSupported(): boolean {
  if (typeof document === "undefined") {
    return false;
  }
  try {
    const canvas = document.createElement("canvas");
    const gl = canvas.getContext("webgl2") ?? canvas.getContext("webgl");
    return Boolean(gl);
  } catch {
    return false;
  }
}

type MappedShop = Shop & { lat: number; lng: number };

function isMappedShop(shop: Shop): shop is MappedShop {
  return (
    typeof shop.lat === "number" &&
    Number.isFinite(shop.lat) &&
    typeof shop.lng === "number" &&
    Number.isFinite(shop.lng)
  );
}

function buildMarkerElement(shop: MappedShop, selected: boolean): HTMLButtonElement {
  const status = formatOpenStatus(shop);
  const el = document.createElement("button");
  el.type = "button";
  el.className = `shop-marker shop-marker--${status.tone}${selected ? " shop-marker--selected" : ""}`;
  el.setAttribute("aria-label", shop.name);
  el.setAttribute("aria-pressed", selected ? "true" : "false");
  el.title = shop.name;

  const dot = document.createElement("span");
  dot.className = "shop-marker__dot";
  el.appendChild(dot);
  return el;
}

export function ShopMap({ shops, selectedShopId, onSelectShop, visible = true }: ShopMapProps) {
  const { theme } = useTheme();
  const webglSupported = useMemo(() => isWebGLSupported(), []);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const mapRef = useRef<maplibregl.Map | null>(null);
  const markersRef = useRef<Map<string, { marker: maplibregl.Marker; el: HTMLButtonElement }>>(
    new Map(),
  );
  const lastBoundsKeyRef = useRef<string>("");
  const lastStyleRef = useRef<string>("");
  const onSelectRef = useRef(onSelectShop);
  onSelectRef.current = onSelectShop;

  const mappedShops = useMemo(() => shops.filter(isMappedShop), [shops]);
  const unmappedCount = shops.length - mappedShops.length;
  const selectedShop = useMemo(
    () => mappedShops.find((s) => s.id === selectedShopId) ?? null,
    [mappedShops, selectedShopId],
  );
  const boundsKey = useMemo(
    () => mappedShops.map((s) => s.id).sort().join("|"),
    [mappedShops],
  );

  // Initialize MapLibre map once when WebGL is supported.
  useEffect(() => {
    if (!webglSupported || !containerRef.current) {
      return;
    }
    const style = resolveMapStyle(theme);
    const map = new maplibregl.Map({
      container: containerRef.current,
      style,
      center: DEFAULT_CENTER,
      zoom: DEFAULT_ZOOM,
      attributionControl: { compact: true },
    });
    lastStyleRef.current = style;
    map.addControl(new maplibregl.NavigationControl({ showCompass: false }), "top-right");
    mapRef.current = map;
    const markers = markersRef.current;

    return () => {
      for (const entry of markers.values()) {
        entry.marker.remove();
      }
      markers.clear();
      lastBoundsKeyRef.current = "";
      map.remove();
      mapRef.current = null;
    };
    // Theme updates are synced in the dedicated effect below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [webglSupported]);

  // Keep map basemap aligned with app theme preference.
  useEffect(() => {
    const map = mapRef.current;
    if (!map) {
      return;
    }
    const nextStyle = resolveMapStyle(theme);
    if (lastStyleRef.current !== nextStyle) {
      lastStyleRef.current = nextStyle;
      map.setStyle(nextStyle);
    }
  }, [theme]);

  // Resize map canvas when mobile view switches back to Map tab.
  useEffect(() => {
    if (visible && mapRef.current) {
      mapRef.current.resize();
    }
  }, [visible]);

  // Sync markers and fit bounds when the visible shop set changes.
  useEffect(() => {
    const map = mapRef.current;
    if (!map) {
      return;
    }
    const current = markersRef.current;
    const nextIds = new Set(mappedShops.map((s) => s.id));

    for (const [id, entry] of current.entries()) {
      if (!nextIds.has(id)) {
        entry.marker.remove();
        current.delete(id);
      }
    }

    for (const shop of mappedShops) {
      const isSelected = shop.id === selectedShopId;
      const existing = current.get(shop.id);
      if (existing) {
        existing.marker.setLngLat([shop.lng, shop.lat]);
        const status = formatOpenStatus(shop);
        existing.el.className = `shop-marker shop-marker--${status.tone}${isSelected ? " shop-marker--selected" : ""}`;
        existing.el.setAttribute("aria-pressed", isSelected ? "true" : "false");
        existing.el.setAttribute("aria-label", shop.name);
        continue;
      }

      const el = buildMarkerElement(shop, isSelected);
      el.addEventListener("click", () => {
        onSelectRef.current(shop);
      });
      const marker = new maplibregl.Marker({ element: el, anchor: "center" })
        .setLngLat([shop.lng, shop.lat])
        .addTo(map);
      current.set(shop.id, { marker, el });
    }

    if (boundsKey !== lastBoundsKeyRef.current) {
      lastBoundsKeyRef.current = boundsKey;
      if (mappedShops.length === 1) {
        const only = mappedShops[0]!;
        map.flyTo({ center: [only.lng, only.lat], zoom: 14, duration: 300 });
      } else if (mappedShops.length > 1) {
        const bounds = new maplibregl.LngLatBounds();
        for (const shop of mappedShops) {
          bounds.extend([shop.lng, shop.lat]);
        }
        map.fitBounds(bounds, { padding: 56, maxZoom: 15, duration: 300 });
      }
    }
  }, [mappedShops, selectedShopId, boundsKey]);

  // Gently pan to selected shop marker.
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !selectedShop) {
      return;
    }
    map.easeTo({ center: [selectedShop.lng, selectedShop.lat], duration: 250 });
  }, [selectedShop]);

  if (!webglSupported) {
    return (
      <div className="shop-map shop-map--fallback" role="region" aria-label="Coffee shops map">
        <div className="shop-map__fallback-content">
          <p className="shop-map__fallback-title">Interactive map requires WebGL</p>
          <p className="page-subtitle">
            {mappedShops.length === 0
              ? "No shops with coordinates yet."
              : mappedShops.length === 1
                ? "1 shop has map coordinates."
                : `${mappedShops.length} shops have map coordinates.`}
            {unmappedCount > 0 ? ` ${unmappedCount} without coordinates.` : ""}
          </p>
          {mappedShops.length > 0 ? (
            <div className="shop-map__fallback-list">
              {mappedShops.map((shop) => (
                <button
                  key={shop.id}
                  type="button"
                  className={`explore-chip${shop.id === selectedShopId ? " explore-chip--active" : ""}`}
                  aria-pressed={shop.id === selectedShopId}
                  onClick={() => onSelectShop(shop)}
                >
                  {shop.name}
                </button>
              ))}
            </div>
          ) : null}
        </div>
      </div>
    );
  }

  const selectedLocation = selectedShop ? formatShopLocation(selectedShop) : null;
  const selectedStatus = selectedShop ? formatOpenStatus(selectedShop) : null;

  return (
    <div className="shop-map" role="region" aria-label="Coffee shops map">
      <div ref={containerRef} className="shop-map__canvas" />

      {unmappedCount > 0 ? (
        <div className="shop-map__badge">
          {unmappedCount === 1 ? "1 without coordinates" : `${unmappedCount} without coordinates`}
        </div>
      ) : null}

      {selectedShop && selectedStatus ? (
        <div className="shop-map__preview" role="status">
          <div className="shop-map__preview-body">
            <div className="shop-card__header">
              <div className="shop-card__title-group">
                <strong className="shop-map__preview-title">{selectedShop.name}</strong>
                {selectedLocation ? <span className="shop-card__location">{selectedLocation}</span> : null}
              </div>
              <button
                type="button"
                className="shop-map__preview-close"
                aria-label="Close preview"
                onClick={() => onSelectShop(null)}
              >
                ×
              </button>
            </div>
            <div className="shop-map__preview-meta">
              <span className={`shop-pill shop-pill--${selectedStatus.tone}`}>
                {selectedStatus.label}
              </span>
              {selectedShop.stay_format ? (
                <span className="shop-fact-chip">
                  {STAY_FORMAT_LABELS[selectedShop.stay_format]}
                </span>
              ) : null}
              <Link to={`/shops/${selectedShop.id}`} className="shop-card__detail-link">
                Open shop
              </Link>
            </div>
          </div>
        </div>
      ) : null}
    </div>
  );
}
