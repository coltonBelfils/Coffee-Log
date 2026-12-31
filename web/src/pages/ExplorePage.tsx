import { useEffect, useMemo, useState, type FormEvent } from "react";
import { Link, useSearchParams } from "react-router-dom";
import type { Shop, StayFormat } from "../api/client";
import { ShopCard } from "../components/ShopCard";
import { ShopMap } from "../components/ShopMap";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { SkeletonList } from "../components/ui/Skeleton";
import {
  isStayFormat,
  STAY_FORMAT_LABELS,
  STAY_FORMAT_OPTIONS,
  useShopsInfiniteQuery,
  type ShopFilters,
} from "../state/shops";
import "./ExplorePage.css";

type MobileView = "list" | "map";

export function ExplorePage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const [mobileView, setMobileView] = useState<MobileView>("list");
  const [selectedShopId, setSelectedShopId] = useState<string | null>(null);

  const paramQ = searchParams.get("q") ?? "";
  const paramCity = searchParams.get("city") ?? "";
  const paramStayFormat = searchParams.get("stay_format");
  const openNow = searchParams.get("open_now") === "true";
  const hasWifi = searchParams.get("has_wifi") === "true";
  const hasOutdoorSeating = searchParams.get("has_outdoor_seating") === "true";
  const stayFormat = isStayFormat(paramStayFormat) ? paramStayFormat : undefined;

  const [searchInput, setSearchInput] = useState(paramQ);
  const [cityInput, setCityInput] = useState(paramCity);

  // Sync local text inputs when URL changes externally (e.g. Clear filters / navigation).
  useEffect(() => {
    setSearchInput(paramQ);
  }, [paramQ]);

  useEffect(() => {
    setCityInput(paramCity);
  }, [paramCity]);

  function updateParams(mutate: (next: URLSearchParams) => void) {
    const next = new URLSearchParams(searchParams);
    mutate(next);
    setSearchParams(next, { replace: true });
  }

  // Debounce search text into URL query param.
  useEffect(() => {
    const trimmed = searchInput.trim();
    if (trimmed === paramQ) {
      return;
    }
    const timer = window.setTimeout(() => {
      updateParams((next) => {
        if (trimmed) {
          next.set("q", trimmed);
        } else {
          next.delete("q");
        }
      });
    }, 250);
    return () => window.clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [searchInput, paramQ]);

  useEffect(() => {
    const trimmed = cityInput.trim();
    if (trimmed === paramCity) {
      return;
    }
    const timer = window.setTimeout(() => {
      updateParams((next) => {
        if (trimmed) {
          next.set("city", trimmed);
        } else {
          next.delete("city");
        }
      });
    }, 250);
    return () => window.clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cityInput, paramCity]);

  const filters = useMemo<ShopFilters>(
    () => ({
      q: paramQ || undefined,
      city: paramCity || undefined,
      open_now: openNow ? true : undefined,
      stay_format: stayFormat,
      has_wifi: hasWifi ? true : undefined,
      has_outdoor_seating: hasOutdoorSeating ? true : undefined,
    }),
    [paramQ, paramCity, openNow, stayFormat, hasWifi, hasOutdoorSeating],
  );

  const hasActiveFilters = Boolean(
    filters.q ||
      filters.city ||
      filters.open_now ||
      filters.stay_format ||
      filters.has_wifi ||
      filters.has_outdoor_seating,
  );

  const shopsQuery = useShopsInfiniteQuery(filters);

  const shops = useMemo<Shop[]>(
    () => shopsQuery.data?.pages.flatMap((page) => page.items) ?? [],
    [shopsQuery.data],
  );

  function toggleBoolParam(key: "open_now" | "has_wifi" | "has_outdoor_seating", active: boolean) {
    updateParams((next) => {
      if (active) {
        next.delete(key);
      } else {
        next.set(key, "true");
      }
    });
  }

  function setStayFormatFilter(value: StayFormat | undefined) {
    updateParams((next) => {
      if (!value) {
        next.delete("stay_format");
      } else {
        next.set("stay_format", value);
      }
    });
  }

  function clearFilters() {
    setSearchInput("");
    setCityInput("");
    setSelectedShopId(null);
    setSearchParams(new URLSearchParams(), { replace: true });
  }

  function handleSearchSubmit(e: FormEvent) {
    e.preventDefault();
    const trimmed = searchInput.trim();
    const trimmedCity = cityInput.trim();
    updateParams((next) => {
      if (trimmed) {
        next.set("q", trimmed);
      } else {
        next.delete("q");
      }
      if (trimmedCity) {
        next.set("city", trimmedCity);
      } else {
        next.delete("city");
      }
    });
  }

  const countLabel = shopsQuery.isLoading
    ? "Loading shops…"
    : shopsQuery.isError && shops.length === 0
      ? "Shops unavailable"
      : shops.length === 1
        ? "1 shop"
        : `${shops.length} shops`;

  return (
    <div className="explore-page">
      <header className="explore-header">
        <div className="page-header">
          <h1 className="page-title">Explore</h1>
          <p className="page-subtitle">
            {countLabel}
            {hasActiveFilters ? " matching filters" : " · facts separated from ratings"}
          </p>
        </div>
        <div className="explore-header__actions">
          <div className="ui-segmented explore-view-toggle" role="group" aria-label="View mode">
            <button
              type="button"
              className="ui-segmented__option"
              aria-pressed={mobileView === "list"}
              onClick={() => setMobileView("list")}
            >
              List
            </button>
            <button
              type="button"
              className="ui-segmented__option"
              aria-pressed={mobileView === "map"}
              onClick={() => setMobileView("map")}
            >
              Map
            </button>
          </div>
          <Link to="/shops/new" className="ui-button ui-button--primary">
            Add shop
          </Link>
        </div>
      </header>

      <section className="explore-filters" aria-label="Shop filters">
        <form className="explore-search-row" onSubmit={handleSearchSubmit}>
          <label htmlFor="explore-search" className="sr-only">
            Search coffee shops
          </label>
          <input
            id="explore-search"
            type="search"
            className="ui-field__input explore-search-input"
            placeholder="Search shops, neighborhoods, or streets"
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
          />
          <label htmlFor="explore-city" className="sr-only">
            Filter by city
          </label>
          <input
            id="explore-city"
            type="text"
            className="ui-field__input explore-city-input"
            placeholder="City"
            value={cityInput}
            onChange={(e) => setCityInput(e.target.value)}
          />
          {hasActiveFilters ? (
            <Button type="button" variant="ghost" onClick={clearFilters}>
              Clear filters
            </Button>
          ) : null}
        </form>

        <div className="explore-filter-rows">
          <div className="explore-chip-group" role="group" aria-label="Quick filters">
            <button
              type="button"
              className={`explore-chip${openNow ? " explore-chip--active" : ""}`}
              aria-pressed={openNow}
              onClick={() => toggleBoolParam("open_now", openNow)}
            >
              Open now
            </button>
            <button
              type="button"
              className={`explore-chip${hasWifi ? " explore-chip--active" : ""}`}
              aria-pressed={hasWifi}
              onClick={() => toggleBoolParam("has_wifi", hasWifi)}
            >
              Wi-Fi
            </button>
            <button
              type="button"
              className={`explore-chip${hasOutdoorSeating ? " explore-chip--active" : ""}`}
              aria-pressed={hasOutdoorSeating}
              onClick={() => toggleBoolParam("has_outdoor_seating", hasOutdoorSeating)}
            >
              Outdoor seating
            </button>
          </div>

          <div
            className="ui-segmented explore-format-toggle"
            role="group"
            aria-label="Stay format"
          >
            <button
              type="button"
              className="ui-segmented__option"
              aria-pressed={!stayFormat}
              onClick={() => setStayFormatFilter(undefined)}
            >
              All
            </button>
            {STAY_FORMAT_OPTIONS.map((fmt) => (
              <button
                key={fmt}
                type="button"
                className="ui-segmented__option"
                aria-pressed={stayFormat === fmt}
                onClick={() => setStayFormatFilter(fmt)}
              >
                {STAY_FORMAT_LABELS[fmt]}
              </button>
            ))}
          </div>
        </div>
      </section>

      {shopsQuery.isError ? (
        <Notice tone="error">Unable to load coffee shops: {shopsQuery.error.message}</Notice>
      ) : null}

      <div className={`explore-split explore-split--${mobileView}`}>
        <div className="explore-list-pane" aria-label="Shop results">
          {shopsQuery.isLoading ? (
            <div className="stack-md">
              <p className="page-subtitle sr-only">Loading coffee shops…</p>
              <SkeletonList count={3} />
            </div>
          ) : shopsQuery.isError && shops.length === 0 ? null : shops.length === 0 ? (
            hasActiveFilters ? (
              <Card
                title="No shops match these filters"
                description="Try loosening your search terms or clearing active filters."
              >
                <div>
                  <Button type="button" variant="secondary" onClick={clearFilters}>
                    Clear filters
                  </Button>
                </div>
              </Card>
            ) : (
              <Card
                title="No coffee shops yet"
                description="Add your first shop to start tracking hours, seating, Wi-Fi facts, and your own ratings."
              >
                <div>
                  <Link to="/shops/new" className="ui-button ui-button--primary">
                    Add your first shop
                  </Link>
                </div>
              </Card>
            )
          ) : (
            <div className="explore-list">
              {shops.map((shop) => (
                <ShopCard
                  key={shop.id}
                  shop={shop}
                  selected={shop.id === selectedShopId}
                  onSelect={(clicked) => setSelectedShopId(clicked.id)}
                />
              ))}
              {shopsQuery.hasNextPage ? (
                <div className="explore-load-more">
                  <Button
                    type="button"
                    variant="secondary"
                    loading={shopsQuery.isFetchingNextPage}
                    onClick={() => void shopsQuery.fetchNextPage()}
                  >
                    Load more
                  </Button>
                </div>
              ) : null}
            </div>
          )}
        </div>

        <div className="explore-map-pane">
          <ShopMap
            shops={shops}
            selectedShopId={selectedShopId}
            onSelectShop={(shop) => setSelectedShopId(shop?.id ?? null)}
            visible={mobileView === "map"}
          />
        </div>
      </div>
    </div>
  );
}
