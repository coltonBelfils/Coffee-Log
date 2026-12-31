import { useEffect, useId, useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import type { BeanStatus, ProcessingMethod, RoastLevel, RoastStyle } from "../api/client";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { SkeletonList } from "../components/ui/Skeleton";
import {
  BEAN_STATUS_LABELS,
  BEAN_STATUS_OPTIONS,
  PROCESSING_METHOD_LABELS,
  PROCESSING_METHOD_OPTIONS,
  ROAST_LEVEL_LABELS,
  ROAST_LEVEL_OPTIONS,
  ROAST_STYLE_LABELS,
  ROAST_STYLE_OPTIONS,
  useBeansInfiniteQuery,
  useRoastersQuery,
  type BeanFilters,
} from "../state/catalog";
import "./BeansLibraryPage.css";
import "./ExplorePage.css";

function isRoastLevel(v: string | null): v is RoastLevel {
  return Boolean(v && ROAST_LEVEL_OPTIONS.includes(v as RoastLevel));
}

function isRoastStyle(v: string | null): v is RoastStyle {
  return Boolean(v && ROAST_STYLE_OPTIONS.includes(v as RoastStyle));
}

function isProcessingMethod(v: string | null): v is ProcessingMethod {
  return Boolean(v && PROCESSING_METHOD_OPTIONS.includes(v as ProcessingMethod));
}

function isBeanStatus(v: string | null): v is BeanStatus {
  return Boolean(v && BEAN_STATUS_OPTIONS.includes(v as BeanStatus));
}

function statusPillTone(status: BeanStatus): "positive" | "neutral" | "negative" {
  if (status === "in_stock") {
    return "positive";
  }
  if (status === "retired") {
    return "negative";
  }
  return "neutral";
}

export function BeansLibraryPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const searchId = useId();
  const originId = useId();
  const tastingNoteId = useId();
  const roasterSelectId = useId();
  const advancedFiltersId = useId();
  const [mobileFiltersOpen, setMobileFiltersOpen] = useState(false);

  const paramQ = searchParams.get("q") ?? "";
  const paramOrigin = searchParams.get("origin_country") ?? "";
  const paramNote = searchParams.get("tasting_note") ?? "";
  const paramRoasterId = searchParams.get("roaster_id") ?? "";
  const paramRoastLevel = searchParams.get("roast_level");
  const paramRoastStyle = searchParams.get("roast_style");
  const paramProcess = searchParams.get("processing_method");
  const paramStatus = searchParams.get("status");
  const isDecaf = searchParams.get("is_decaf") === "true";

  const roastLevel = isRoastLevel(paramRoastLevel) ? paramRoastLevel : undefined;
  const roastStyle = isRoastStyle(paramRoastStyle) ? paramRoastStyle : undefined;
  const processingMethod = isProcessingMethod(paramProcess) ? paramProcess : undefined;
  const status = isBeanStatus(paramStatus) ? paramStatus : undefined;

  const [qInput, setQInput] = useState(paramQ);
  const [originInput, setOriginInput] = useState(paramOrigin);
  const [noteInput, setNoteInput] = useState(paramNote);

  useEffect(() => {
    setQInput(paramQ);
  }, [paramQ]);
  useEffect(() => {
    setOriginInput(paramOrigin);
  }, [paramOrigin]);
  useEffect(() => {
    setNoteInput(paramNote);
  }, [paramNote]);

  function updateParams(mutate: (next: URLSearchParams) => void) {
    const next = new URLSearchParams(searchParams);
    mutate(next);
    setSearchParams(next, { replace: true });
  }

  useEffect(() => {
    const trimmed = qInput.trim();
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
  }, [qInput, paramQ]);

  useEffect(() => {
    const trimmed = originInput.trim();
    if (trimmed === paramOrigin) {
      return;
    }
    const timer = window.setTimeout(() => {
      updateParams((next) => {
        if (trimmed) {
          next.set("origin_country", trimmed);
        } else {
          next.delete("origin_country");
        }
      });
    }, 250);
    return () => window.clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [originInput, paramOrigin]);

  useEffect(() => {
    const trimmed = noteInput.trim();
    if (trimmed === paramNote) {
      return;
    }
    const timer = window.setTimeout(() => {
      updateParams((next) => {
        if (trimmed) {
          next.set("tasting_note", trimmed);
        } else {
          next.delete("tasting_note");
        }
      });
    }, 250);
    return () => window.clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [noteInput, paramNote]);

  const filters = useMemo<BeanFilters>(
    () => ({
      q: paramQ || undefined,
      origin_country: paramOrigin || undefined,
      tasting_note: paramNote || undefined,
      roaster_id: paramRoasterId || undefined,
      roast_level: roastLevel,
      roast_style: roastStyle,
      processing_method: processingMethod,
      status,
      is_decaf: isDecaf ? true : undefined,
    }),
    [
      paramQ,
      paramOrigin,
      paramNote,
      paramRoasterId,
      roastLevel,
      roastStyle,
      processingMethod,
      status,
      isDecaf,
    ],
  );

  const advancedFilterCount = [
    filters.origin_country,
    filters.tasting_note,
    filters.roaster_id,
    filters.roast_level,
    filters.roast_style,
    filters.processing_method,
    filters.status,
    filters.is_decaf ? "true" : undefined,
  ].filter(Boolean).length;

  const hasActiveFilters = Boolean(filters.q) || advancedFilterCount > 0;

  const roastersQuery = useRoastersQuery({ limit: 100, retry: false });
  const beansQuery = useBeansInfiniteQuery(filters);

  const beans = useMemo(
    () => beansQuery.data?.pages.flatMap((page) => page.items) ?? [],
    [beansQuery.data],
  );

  function toggleParam(key: string, value: string, active: boolean) {
    updateParams((next) => {
      if (active) {
        next.delete(key);
      } else {
        next.set(key, value);
      }
    });
  }

  function clearFilters() {
    setQInput("");
    setOriginInput("");
    setNoteInput("");
    setSearchParams(new URLSearchParams(), { replace: true });
  }

  const countLabel = beansQuery.isLoading
    ? "Loading beans…"
    : beansQuery.isError && beans.length === 0
      ? "Beans unavailable"
      : beans.length === 1
        ? "1 bean"
        : `${beans.length} beans`;

  return (
    <div className="catalog-page">
      <header className="catalog-header">
        <div className="page-header">
          <h1 className="page-title">Beans Library</h1>
          <p className="page-subtitle tabular-nums">
            {countLabel}
            {hasActiveFilters ? " matching filters" : " · specific roasts, origins, and processing"}
          </p>
        </div>
        <div className="catalog-header__actions">
          <nav className="catalog-switcher" aria-label="Catalog section">
            <Link to="/beans" className="catalog-switcher__link catalog-switcher__link--active">
              Beans
            </Link>
            <Link to="/roasters" className="catalog-switcher__link">
              Roasters
            </Link>
          </nav>
          <Link to="/beans/new" className="ui-button ui-button--primary">
            Add bean
          </Link>
        </div>
      </header>

      <section className="catalog-filters" aria-label="Bean filters">
        <div className="catalog-filters__primary">
          <div className="ui-field">
            <label htmlFor={searchId} className="sr-only">
              Search beans
            </label>
            <input
              id={searchId}
              type="search"
              className="ui-field__input"
              placeholder="Search beans, varietals, or notes"
              value={qInput}
              onChange={(e) => setQInput(e.target.value)}
            />
          </div>
          <Button
            type="button"
            variant={mobileFiltersOpen || advancedFilterCount > 0 ? "secondary" : "ghost"}
            className="catalog-filters__toggle"
            aria-expanded={mobileFiltersOpen}
            aria-controls={advancedFiltersId}
            onClick={() => setMobileFiltersOpen((open) => !open)}
          >
            {advancedFilterCount > 0 ? `Filters (${advancedFilterCount})` : "Filters"}
          </Button>
        </div>

        <div
          id={advancedFiltersId}
          className={`catalog-filters__advanced${mobileFiltersOpen ? " catalog-filters__advanced--open" : ""}`}
        >
        <div className="catalog-search-grid">
          <div className="ui-field">
            <label htmlFor={originId} className="sr-only">
              Origin country
            </label>
            <input
              id={originId}
              type="text"
              className="ui-field__input"
              placeholder="Origin country"
              value={originInput}
              onChange={(e) => setOriginInput(e.target.value)}
            />
          </div>
          <div className="ui-field">
            <label htmlFor={tastingNoteId} className="sr-only">
              Roaster tasting note
            </label>
            <input
              id={tastingNoteId}
              type="text"
              className="ui-field__input"
              placeholder="Tasting note"
              value={noteInput}
              onChange={(e) => setNoteInput(e.target.value)}
            />
          </div>
          <div className="ui-field">
            <label htmlFor={roasterSelectId} className="sr-only">
              Roaster
            </label>
            <select
              id={roasterSelectId}
              className="ui-field__input"
              value={paramRoasterId}
              onChange={(e) =>
                updateParams((next) => {
                  if (e.target.value) {
                    next.set("roaster_id", e.target.value);
                  } else {
                    next.delete("roaster_id");
                  }
                })
              }
            >
              <option value="">All roasters</option>
              {(roastersQuery.data?.items ?? []).map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name}
                </option>
              ))}
            </select>
          </div>
        </div>

        <div className="catalog-filter-row" role="group" aria-label="Roast style">
          <span className="catalog-filter-label">Style</span>
          <div className="ui-segmented explore-format-toggle">
            <button
              type="button"
              className="ui-segmented__option"
              aria-pressed={!roastStyle}
              onClick={() => updateParams((next) => next.delete("roast_style"))}
            >
              All
            </button>
            {ROAST_STYLE_OPTIONS.map((opt) => (
              <button
                key={opt}
                type="button"
                className="ui-segmented__option"
                aria-pressed={roastStyle === opt}
                onClick={() => toggleParam("roast_style", opt, roastStyle === opt)}
              >
                {ROAST_STYLE_LABELS[opt]}
              </button>
            ))}
          </div>

          <button
            type="button"
            className={`explore-chip${isDecaf ? " explore-chip--active" : ""}`}
            aria-pressed={isDecaf}
            onClick={() => toggleParam("is_decaf", "true", isDecaf)}
          >
            Decaf only
          </button>

          {hasActiveFilters ? (
            <Button type="button" variant="ghost" onClick={clearFilters}>
              Clear filters
            </Button>
          ) : null}
        </div>

        <div className="catalog-filter-row" role="group" aria-label="Roast level">
          <span className="catalog-filter-label">Roast</span>
          {ROAST_LEVEL_OPTIONS.map((opt) => (
            <button
              key={opt}
              type="button"
              className={`explore-chip${roastLevel === opt ? " explore-chip--active" : ""}`}
              aria-pressed={roastLevel === opt}
              onClick={() => toggleParam("roast_level", opt, roastLevel === opt)}
            >
              {ROAST_LEVEL_LABELS[opt]}
            </button>
          ))}
        </div>

        <div className="catalog-filter-row" role="group" aria-label="Processing method">
          <span className="catalog-filter-label">Process</span>
          {PROCESSING_METHOD_OPTIONS.map((opt) => (
            <button
              key={opt}
              type="button"
              className={`explore-chip${processingMethod === opt ? " explore-chip--active" : ""}`}
              aria-pressed={processingMethod === opt}
              onClick={() => toggleParam("processing_method", opt, processingMethod === opt)}
            >
              {PROCESSING_METHOD_LABELS[opt]}
            </button>
          ))}
        </div>

        <div className="catalog-filter-row" role="group" aria-label="Availability status">
          <span className="catalog-filter-label">Status</span>
          {BEAN_STATUS_OPTIONS.map((opt) => (
            <button
              key={opt}
              type="button"
              className={`explore-chip${status === opt ? " explore-chip--active" : ""}`}
              aria-pressed={status === opt}
              onClick={() => toggleParam("status", opt, status === opt)}
            >
              {BEAN_STATUS_LABELS[opt]}
            </button>
          ))}
        </div>
        </div>
      </section>

      {beansQuery.isError ? (
        <Notice tone="error">Unable to load beans: {beansQuery.error.message}</Notice>
      ) : null}

      {beansQuery.isLoading ? (
        <div className="stack-md">
          <p className="page-subtitle sr-only">Loading beans…</p>
          <SkeletonList count={4} />
        </div>
      ) : beansQuery.isError && beans.length === 0 ? null : beans.length === 0 ? (
        hasActiveFilters ? (
          <Card
            title="No beans match these filters"
            description="Try broadening your search, origin, or roast filters."
          >
            <div>
              <Button type="button" variant="secondary" onClick={clearFilters}>
                Clear filters
              </Button>
            </div>
          </Card>
        ) : (
          <Card
            title="No beans cataloged yet"
            description="Add a specific roast release to track origins, processing, tasting notes, and brew recipes."
          >
            <div>
              <Link to="/beans/new" className="ui-button ui-button--primary">
                Add your first bean
              </Link>
            </div>
          </Card>
        )
      ) : (
        <>
          <div className="catalog-grid">
            {beans.map((bean) => {
              const originText =
                bean.origins && bean.origins.length > 0
                  ? bean.origins
                      .map((o) => [o.country, o.region].filter(Boolean).join(" · "))
                      .join(", ")
                  : null;
              const notes = bean.roaster_tasting_notes ?? [];

              return (
                <article key={bean.id} className="catalog-card">
                  <div className="catalog-card__header">
                    <div className="catalog-card__title-group">
                      <Link to={`/beans/${bean.id}`} className="catalog-card__title">
                        {bean.name}
                      </Link>
                      {bean.roaster_name ? (
                        <span className="catalog-card__subtitle">
                          <Link to={`/roasters/${bean.roaster_id}`}>{bean.roaster_name}</Link>
                        </span>
                      ) : null}
                    </div>
                    <span className={`shop-pill shop-pill--${statusPillTone(bean.status)}`}>
                      {BEAN_STATUS_LABELS[bean.status]}
                    </span>
                  </div>

                  <div className="detail-chip-list">
                    {bean.roast_level ? (
                      <span className="shop-fact-chip">{ROAST_LEVEL_LABELS[bean.roast_level]}</span>
                    ) : null}
                    {bean.roast_style ? (
                      <span className="shop-fact-chip">{ROAST_STYLE_LABELS[bean.roast_style]}</span>
                    ) : null}
                    {bean.processing_method ? (
                      <span className="shop-fact-chip">
                        {PROCESSING_METHOD_LABELS[bean.processing_method]}
                      </span>
                    ) : null}
                    {bean.is_blend ? <span className="shop-fact-chip">Blend</span> : null}
                    {bean.is_decaf ? <span className="shop-fact-chip">Decaf</span> : null}
                  </div>

                  {originText ? (
                    <div className="catalog-card__meta">
                      <span>Origin: {originText}</span>
                    </div>
                  ) : null}

                  {notes.length > 0 ? (
                    <div className="catalog-card__notes">
                      <span className="detail-eyebrow">Roaster bag notes</span>
                      <span className="detail-muted">{notes.join(" · ")}</span>
                    </div>
                  ) : null}
                </article>
              );
            })}
          </div>

          {beansQuery.hasNextPage ? (
            <div className="explore-load-more">
              <Button
                type="button"
                variant="secondary"
                loading={beansQuery.isFetchingNextPage}
                onClick={() => void beansQuery.fetchNextPage()}
              >
                Load more
              </Button>
            </div>
          ) : null}
        </>
      )}
    </div>
  );
}
