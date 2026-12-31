import { useMemo } from "react";
import { Link, useParams } from "react-router-dom";
import { ApiProblemError, type PhotoCategory, type User } from "../api/client";
import { PhotoGallery } from "../components/PhotoGallery";
import { PrivateNotePanel } from "../components/PrivateNotePanel";
import { RevisionHistoryPanel } from "../components/RevisionHistoryPanel";
import { SaveToListControl } from "../components/SaveToListControl";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { SkeletonDetail } from "../components/ui/Skeleton";
import {
  BEAN_STATUS_LABELS,
  PROCESSING_METHOD_LABELS,
  ROAST_LEVEL_LABELS,
  ROAST_STYLE_LABELS,
  roasterKeys,
  useBeansInfiniteQuery,
  useRoasterDetailQuery,
} from "../state/catalog";
import { isNoteWithheld } from "../state/notes";
import "./BeansLibraryPage.css";
import "./ShopDetailPage.css";

const ROASTER_PHOTO_CATEGORIES: readonly PhotoCategory[] = [
  "equipment",
  "bean_bag",
  "roast",
  "exterior",
  "interior",
];

function safeHttpUrl(raw: string | null | undefined): string | null {
  if (!raw?.trim()) {
    return null;
  }
  try {
    const parsed = new URL(raw.trim());
    return parsed.protocol === "http:" || parsed.protocol === "https:" ? parsed.toString() : null;
  } catch {
    return null;
  }
}

export interface RoasterDetailPageProps {
  currentUser?: User | null;
  userCount?: number;
}

export function RoasterDetailPage({ currentUser, userCount = 1 }: RoasterDetailPageProps) {
  const { roasterId } = useParams<{ roasterId: string }>();
  const detailQuery = useRoasterDetailQuery(roasterId);
  const beansQuery = useBeansInfiniteQuery({ roaster_id: roasterId }, 50, Boolean(roasterId));

  const beans = useMemo(
    () => beansQuery.data?.pages.flatMap((p) => p.items) ?? [],
    [beansQuery.data],
  );

  if (detailQuery.isLoading) {
    return (
      <div className="shop-detail-page">
        <Link to="/roasters" className="detail-back-link">
          ← Roasters
        </Link>
        <p className="detail-loading sr-only">Loading roaster…</p>
        <SkeletonDetail />
      </div>
    );
  }

  if (detailQuery.isError) {
    const isNotFound =
      detailQuery.error instanceof ApiProblemError && detailQuery.error.status === 404;
    if (isNotFound) {
      return (
        <div className="shop-detail-page">
          <Link to="/roasters" className="detail-back-link">
            ← Roasters
          </Link>
          <Card title="Roaster not found" description="This roaster may have been removed.">
            <div>
              <Link to="/roasters" className="ui-button ui-button--secondary">
                Back to Roasters
              </Link>
            </div>
          </Card>
        </div>
      );
    }
    return (
      <div className="shop-detail-page">
        <Link to="/roasters" className="detail-back-link">
          ← Roasters
        </Link>
        <Notice tone="error">Unable to load roaster: {detailQuery.error.message}</Notice>
        <div>
          <Button variant="secondary" onClick={() => void detailQuery.refetch()}>
            Retry
          </Button>
        </div>
      </div>
    );
  }

  const detail = detailQuery.data;
  if (!detail) {
    return null;
  }
  const { roaster } = detail;
  const location = [roaster.city, roaster.region, roaster.country_code]
    .filter((p): p is string => Boolean(p && p.trim()))
    .join(", ");
  const websiteUrl = safeHttpUrl(roaster.website_url);

  return (
    <div className="shop-detail-page">
      <Link to="/roasters" className="detail-back-link">
        ← Roasters
      </Link>

      <header className="detail-header">
        <div className="detail-header__main">
          <h1 className="page-title">{roaster.name}</h1>
          {location ? <p className="page-subtitle">{location}</p> : null}
        </div>
        <div className="detail-header__actions">
          <SaveToListControl
            targetType="roaster"
            targetId={roaster.id}
            targetName={roaster.name}
            currentUser={currentUser}
            isMultiUser={userCount > 1}
          />
          <Link to={`/roasters/${roaster.id}/edit`} className="ui-button ui-button--secondary">
            Edit roaster
          </Link>
        </div>
      </header>

      <section className="detail-section detail-section--facts" aria-labelledby="roaster-facts-h">
        <header className="detail-section__header">
          <div>
            <p className="detail-eyebrow">Canonical facts · Shared catalog</p>
            <h2 id="roaster-facts-h" className="detail-section__title">
              Facts
            </h2>
          </div>
        </header>

        <div className="key-value-list">
          {location ? (
            <div className="key-value-row">
              <span className="key-label">Location</span>
              <span className="detail-kv-value">{location}</span>
            </div>
          ) : null}
          {websiteUrl ? (
            <div className="key-value-row">
              <span className="key-label">Website</span>
              <a
                href={websiteUrl}
                target="_blank"
                rel="noopener noreferrer"
                className="detail-external-link"
              >
                {websiteUrl.replace(/^https?:\/\/(www\.)?/, "")}
              </a>
            </div>
          ) : null}
          {roaster.description?.trim() ? (
            <div className="key-value-row detail-kv-row--top">
              <span className="key-label">Description</span>
              <span className="detail-kv-value">{roaster.description.trim()}</span>
            </div>
          ) : null}
          {!location && !websiteUrl && !roaster.description?.trim() ? (
            <p className="detail-muted">No additional roaster details recorded yet.</p>
          ) : null}
        </div>

        <RevisionHistoryPanel
          entityType="roaster"
          entityId={roaster.id}
          currentVersion={roaster.version}
          isMultiUser={userCount > 1}
        />
      </section>

      <section className="detail-section detail-section--catalog" aria-labelledby="roaster-beans-h">
        <header className="detail-section__header">
          <div>
            <p className="detail-eyebrow">Roast catalog</p>
            <h2 id="roaster-beans-h" className="detail-section__title">
              Beans
              {beans.length > 0 ? <span className="detail-count-badge">{beans.length}</span> : null}
            </h2>
          </div>
          <Link
            to={`/beans/new?roaster_id=${encodeURIComponent(roaster.id)}`}
            className="ui-button ui-button--secondary"
          >
            Add bean
          </Link>
        </header>

        {beansQuery.isLoading ? (
          <p className="detail-muted">Loading beans…</p>
        ) : beansQuery.isError ? (
          <Notice tone="error">Unable to load beans: {beansQuery.error.message}</Notice>
        ) : beans.length === 0 ? (
          <p className="detail-muted">No beans cataloged for this roaster yet.</p>
        ) : (
          <div className="catalog-item-list">
            {beans.map((bean) => (
              <article key={bean.id} className="catalog-item-row">
                <div className="catalog-item-row__top">
                  <div className="catalog-item-row__main">
                    <Link to={`/beans/${bean.id}`} className="catalog-item-row__title">
                      {bean.name}
                    </Link>
                    <div className="detail-chip-list">
                      <span className="shop-fact-chip">{BEAN_STATUS_LABELS[bean.status]}</span>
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
                    </div>
                  </div>
                </div>
              </article>
            ))}
          </div>
        )}
      </section>

      <PhotoGallery
        targetType="roaster"
        targetId={roaster.id}
        targetName={roaster.name}
        categories={ROASTER_PHOTO_CATEGORIES}
        defaultCategory="equipment"
        invalidateKeys={[roasterKeys.detail(roaster.id)]}
        photos={detail.photos ?? []}
        currentUser={currentUser}
        isMultiUser={userCount > 1}
      />

      <PrivateNotePanel
        targetType="roaster"
        targetId={roaster.id}
        existingNote={detail.my_note}
        withheld={isNoteWithheld(detail)}
        invalidateKeys={[roasterKeys.detail(roaster.id)]}
      />
    </div>
  );
}
