import { useEffect, useId, useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { useRoastersInfiniteQuery } from "../state/catalog";
import "./BeansLibraryPage.css";
import "./ExplorePage.css";

function formatRoasterLocation(roaster: {
  city?: string | null;
  region?: string | null;
  country_code?: string | null;
}): string | null {
  const parts = [roaster.city, roaster.region, roaster.country_code].filter(
    (p): p is string => Boolean(p && p.trim()),
  );
  return parts.length > 0 ? parts.join(", ") : null;
}

export function RoastersPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const searchId = useId();
  const paramQ = searchParams.get("q") ?? "";
  const [qInput, setQInput] = useState(paramQ);

  useEffect(() => {
    setQInput(paramQ);
  }, [paramQ]);

  useEffect(() => {
    const trimmed = qInput.trim();
    if (trimmed === paramQ) {
      return;
    }
    const timer = window.setTimeout(() => {
      const next = new URLSearchParams(searchParams);
      if (trimmed) {
        next.set("q", trimmed);
      } else {
        next.delete("q");
      }
      setSearchParams(next, { replace: true });
    }, 250);
    return () => window.clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [qInput, paramQ]);

  const roastersQuery = useRoastersInfiniteQuery(paramQ || undefined);
  const roasters = useMemo(
    () => roastersQuery.data?.pages.flatMap((page) => page.items) ?? [],
    [roastersQuery.data],
  );

  const countLabel = roastersQuery.isLoading
    ? "Loading roasters…"
    : roastersQuery.isError && roasters.length === 0
      ? "Roasters unavailable"
      : roasters.length === 1
        ? "1 roaster"
        : `${roasters.length} roasters`;

  return (
    <div className="catalog-page">
      <header className="catalog-header">
        <div className="page-header">
          <h1 className="page-title">Roasters</h1>
          <p className="page-subtitle">
            {countLabel} · canonical roaster directory
          </p>
        </div>
        <div className="catalog-header__actions">
          <nav className="catalog-switcher" aria-label="Catalog section">
            <Link to="/beans" className="catalog-switcher__link">
              Beans
            </Link>
            <Link to="/roasters" className="catalog-switcher__link catalog-switcher__link--active">
              Roasters
            </Link>
          </nav>
          <Link to="/roasters/new" className="ui-button ui-button--primary">
            Add roaster
          </Link>
        </div>
      </header>

      <section className="catalog-filters" aria-label="Roaster search">
        <div className="explore-search-row">
          <label htmlFor={searchId} className="sr-only">
            Search roasters
          </label>
          <input
            id={searchId}
            type="search"
            className="ui-field__input explore-search-input"
            placeholder="Search roasters by name, city, or description"
            value={qInput}
            onChange={(e) => setQInput(e.target.value)}
          />
          {paramQ ? (
            <Button
              type="button"
              variant="ghost"
              onClick={() => {
                setQInput("");
                setSearchParams(new URLSearchParams(), { replace: true });
              }}
            >
              Clear search
            </Button>
          ) : null}
        </div>
      </section>

      {roastersQuery.isError ? (
        <Notice tone="error">Unable to load roasters: {roastersQuery.error.message}</Notice>
      ) : null}

      {roastersQuery.isLoading ? (
        <p className="page-subtitle">Loading roasters…</p>
      ) : roastersQuery.isError && roasters.length === 0 ? null : roasters.length === 0 ? (
        <Card
          title={paramQ ? "No matching roasters" : "No roasters yet"}
          description={
            paramQ
              ? "Try a different search term or clear your filter."
              : "Add a roaster to catalog specific bean releases and link shops that roast in-house."
          }
        >
          <div>
            {paramQ ? (
              <Button
                type="button"
                variant="secondary"
                onClick={() => {
                  setQInput("");
                  setSearchParams(new URLSearchParams(), { replace: true });
                }}
              >
                Clear search
              </Button>
            ) : (
              <Link to="/roasters/new" className="ui-button ui-button--primary">
                Add your first roaster
              </Link>
            )}
          </div>
        </Card>
      ) : (
        <>
          <div className="catalog-grid">
            {roasters.map((roaster) => {
              const loc = formatRoasterLocation(roaster);
              return (
                <article key={roaster.id} className="catalog-card">
                  <div className="catalog-card__header">
                    <div className="catalog-card__title-group">
                      <Link to={`/roasters/${roaster.id}`} className="catalog-card__title">
                        {roaster.name}
                      </Link>
                      {loc ? <span className="catalog-card__subtitle">{loc}</span> : null}
                    </div>
                  </div>
                  {roaster.description?.trim() ? (
                    <p className="detail-muted">{roaster.description.trim()}</p>
                  ) : null}
                </article>
              );
            })}
          </div>

          {roastersQuery.hasNextPage ? (
            <div className="explore-load-more">
              <Button
                type="button"
                variant="secondary"
                loading={roastersQuery.isFetchingNextPage}
                onClick={() => void roastersQuery.fetchNextPage()}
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
