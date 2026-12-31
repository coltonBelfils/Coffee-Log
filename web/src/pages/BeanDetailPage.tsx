import { Link, useParams } from "react-router-dom";
import {
  ApiProblemError,
  type BeanReview,
  type BeanReviewSummary,
  type BeanStatus,
  type PhotoCategory,
  type User,
} from "../api/client";
import { BeanReviewForm } from "../components/BeanReviewForm";
import { PhotoGallery } from "../components/PhotoGallery";
import { PrivateNotePanel } from "../components/PrivateNotePanel";
import { SaveToListControl } from "../components/SaveToListControl";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { SkeletonDetail } from "../components/ui/Skeleton";
import {
  BEAN_BINARY_SCALES,
  BEAN_COARSE_SCALES,
  formatBinaryValue,
  formatCoarseValue,
  summarizeBinaryCounts,
  summarizeCoarseMode,
} from "../config/ratings";
import { useAuthStatus } from "../state/auth";
import {
  BEAN_STATUS_LABELS,
  beanKeys,
  PROCESSING_METHOD_LABELS,
  ROAST_LEVEL_LABELS,
  ROAST_STYLE_LABELS,
  SHOP_BEAN_AVAILABILITY_LABELS,
  useBeanDetailQuery,
  useBeanReviewsQuery,
} from "../state/catalog";
import { formatPriceCents } from "../state/menu";
import "./BeansLibraryPage.css";
import "./ShopDetailPage.css";

const BEAN_PHOTO_CATEGORIES: readonly PhotoCategory[] = [
  "bean_bag",
  "roast",
  "drink",
  "equipment",
];

function statusTone(status: BeanStatus): "positive" | "neutral" | "negative" {
  if (status === "in_stock") return "positive";
  if (status === "retired") return "negative";
  return "neutral";
}

function collectBeanReviewChips(review: BeanReview): string[] {
  const chips: string[] = [];
  const overall = formatCoarseValue(review.overall_rating, BEAN_COARSE_SCALES.overall_rating.labels);
  if (overall) chips.push(`Overall: ${overall}`);
  const buy = formatBinaryValue(review.would_buy_again);
  if (buy) chips.push(`Would buy again: ${buy}`);
  if (review.brew_method?.trim()) chips.push(`Brew: ${review.brew_method.trim()}`);
  const acid = formatCoarseValue(review.sensory_acidity, BEAN_COARSE_SCALES.sensory_acidity.labels);
  if (acid) chips.push(`Acidity: ${acid}`);
  const sweet = formatCoarseValue(
    review.sensory_sweetness,
    BEAN_COARSE_SCALES.sensory_sweetness.labels,
  );
  if (sweet) chips.push(`Sweetness: ${sweet}`);
  const body = formatCoarseValue(review.sensory_body, BEAN_COARSE_SCALES.sensory_body.labels);
  if (body) chips.push(`Body: ${body}`);
  const clarity = formatCoarseValue(
    review.sensory_clarity,
    BEAN_COARSE_SCALES.sensory_clarity.labels,
  );
  if (clarity) chips.push(`Clarity: ${clarity}`);
  return chips;
}

function BeanCommunitySummary({ summary }: { summary: BeanReviewSummary }) {
  const overall = summarizeCoarseMode(summary.overall_rating, BEAN_COARSE_SCALES.overall_rating.labels);
  const buy = summarizeBinaryCounts(summary.would_buy_again);
  const acidity = summarizeCoarseMode(summary.sensory_acidity, BEAN_COARSE_SCALES.sensory_acidity.labels);
  const sweetness = summarizeCoarseMode(
    summary.sensory_sweetness,
    BEAN_COARSE_SCALES.sensory_sweetness.labels,
  );
  const body = summarizeCoarseMode(summary.sensory_body, BEAN_COARSE_SCALES.sensory_body.labels);
  const clarity = summarizeCoarseMode(summary.sensory_clarity, BEAN_COARSE_SCALES.sensory_clarity.labels);

  return (
    <div className="detail-subsection community-summary">
      <div className="detail-subsection__header">
        <h3 className="detail-subsection__title">Community summary</h3>
        <span className="detail-muted">
          {summary.review_count === 1 ? "1 review" : `${summary.review_count} reviews`}
        </span>
      </div>
      <div className="key-value-list">
        {overall ? (
          <div className="key-value-row">
            <span className="key-label">{BEAN_COARSE_SCALES.overall_rating.label}</span>
            <span className="detail-summary-val">
              <strong>{overall.modeLabel}</strong>
              <span className="detail-muted">{overall.breakdown}</span>
            </span>
          </div>
        ) : null}
        {buy ? (
          <div className="key-value-row">
            <span className="key-label">{BEAN_BINARY_SCALES.would_buy_again.label}</span>
            <strong>{buy.text}</strong>
          </div>
        ) : null}
        {acidity ? (
          <div className="key-value-row">
            <span className="key-label">{BEAN_COARSE_SCALES.sensory_acidity.label}</span>
            <strong>{acidity.modeLabel}</strong>
          </div>
        ) : null}
        {sweetness ? (
          <div className="key-value-row">
            <span className="key-label">{BEAN_COARSE_SCALES.sensory_sweetness.label}</span>
            <strong>{sweetness.modeLabel}</strong>
          </div>
        ) : null}
        {body ? (
          <div className="key-value-row">
            <span className="key-label">{BEAN_COARSE_SCALES.sensory_body.label}</span>
            <strong>{body.modeLabel}</strong>
          </div>
        ) : null}
        {clarity ? (
          <div className="key-value-row">
            <span className="key-label">{BEAN_COARSE_SCALES.sensory_clarity.label}</span>
            <strong>{clarity.modeLabel}</strong>
          </div>
        ) : null}
      </div>
    </div>
  );
}

export interface BeanDetailPageProps {
  currentUser?: User | null;
  userCount?: number;
}

export function BeanDetailPage({ currentUser, userCount }: BeanDetailPageProps) {
  const { beanId } = useParams<{ beanId: string }>();
  const authStatusQuery = useAuthStatus();
  const effectiveUserCount = userCount ?? authStatusQuery.data?.user_count ?? 1;
  const isMultiUser = effectiveUserCount > 1;

  const detailQuery = useBeanDetailQuery(beanId);
  const reviewsQuery = useBeanReviewsQuery(beanId, isMultiUser && detailQuery.isSuccess);

  if (detailQuery.isLoading) {
    return (
      <div className="shop-detail-page">
        <Link to="/beans" className="detail-back-link">
          ← Beans Library
        </Link>
        <p className="detail-loading sr-only">Loading bean…</p>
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
          <Link to="/beans" className="detail-back-link">
            ← Beans Library
          </Link>
          <Card title="Bean not found" description="This roast may have been removed.">
            <div>
              <Link to="/beans" className="ui-button ui-button--secondary">
                Back to Beans Library
              </Link>
            </div>
          </Card>
        </div>
      );
    }
    return (
      <div className="shop-detail-page">
        <Link to="/beans" className="detail-back-link">
          ← Beans Library
        </Link>
        <Notice tone="error">Unable to load bean: {detailQuery.error.message}</Notice>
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

  const { bean, roaster } = detail;
  const shops = detail.shops ?? [];
  const otherReviews = (reviewsQuery.data?.items ?? []).filter(
    (review) => review.user_id !== currentUser?.id,
  );

  return (
    <div className="shop-detail-page">
      <Link to="/beans" className="detail-back-link">
        ← Beans Library
      </Link>

      <header className="detail-header">
        <div className="detail-header__main">
          <h1 className="page-title">{bean.name}</h1>
          {roaster || bean.roaster_name ? (
            <p className="page-subtitle">
              Roasted by{" "}
              <Link to={`/roasters/${bean.roaster_id}`} className="detail-inline-link">
                {roaster?.name ?? bean.roaster_name}
              </Link>
            </p>
          ) : null}
          <div className="detail-header__pills">
            <span className={`shop-pill shop-pill--${statusTone(bean.status)}`}>
              {BEAN_STATUS_LABELS[bean.status]}
            </span>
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
        </div>
        <div className="detail-header__actions">
          <SaveToListControl
            targetType="bean"
            targetId={bean.id}
            targetName={bean.name}
            currentUser={currentUser}
            isMultiUser={isMultiUser}
          />
          <Link to={`/beans/${bean.id}/edit`} className="ui-button ui-button--secondary">
            Edit bean
          </Link>
        </div>
      </header>

      <section className="detail-section detail-section--facts" aria-labelledby="bean-facts-h">
        <header className="detail-section__header">
          <div>
            <p className="detail-eyebrow">Canonical facts · Shared catalog</p>
            <h2 id="bean-facts-h" className="detail-section__title">
              Specs &amp; Origins
            </h2>
          </div>
        </header>

        <div className="key-value-list">
          {bean.varietal?.trim() ? (
            <div className="key-value-row">
              <span className="key-label">Varietal</span>
              <span className="detail-kv-value">{bean.varietal.trim()}</span>
            </div>
          ) : null}
          {bean.is_decaf && bean.decaf_method?.trim() ? (
            <div className="key-value-row">
              <span className="key-label">Decaf method</span>
              <span className="detail-kv-value">{bean.decaf_method.trim()}</span>
            </div>
          ) : null}
          {bean.description?.trim() ? (
            <div className="key-value-row detail-kv-row--top">
              <span className="key-label">Description</span>
              <span className="detail-kv-value">{bean.description.trim()}</span>
            </div>
          ) : null}
        </div>

        {(bean.origins?.length ?? 0) > 0 ? (
          <div className="detail-subsection">
            <h3 className="detail-subsection__title">Origins</h3>
            <div className="catalog-item-list">
              {bean.origins!.map((o, idx) => {
                const elev =
                  o.elevation_meters_min && o.elevation_meters_max
                    ? `${o.elevation_meters_min}–${o.elevation_meters_max}m`
                    : o.elevation_meters_min
                      ? `${o.elevation_meters_min}m+`
                      : o.elevation_meters_max
                        ? `up to ${o.elevation_meters_max}m`
                        : null;
                return (
                  <div key={`${o.country}-${idx}`} className="catalog-item-row">
                    <div className="catalog-item-row__top">
                      <div className="catalog-item-row__main">
                        <span className="catalog-item-row__title">
                          {[o.country, o.region].filter(Boolean).join(" · ")}
                        </span>
                        <div className="detail-chip-list">
                          {o.farm_or_producer ? (
                            <span className="shop-fact-chip">{o.farm_or_producer}</span>
                          ) : null}
                          {elev ? <span className="shop-fact-chip">{elev}</span> : null}
                          {typeof o.percentage === "number" ? (
                            <span className="shop-fact-chip">{o.percentage}%</span>
                          ) : null}
                        </div>
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        ) : null}

        {(bean.roaster_tasting_notes?.length ?? 0) > 0 ? (
          <div className="detail-subsection">
            <div className="detail-subsection__header">
              <h3 className="detail-subsection__title">Roaster tasting notes</h3>
              <span className="detail-eyebrow">Printed on bag · Catalog fact</span>
            </div>
            <div className="detail-chip-list">
              {bean.roaster_tasting_notes!.map((note) => (
                <span key={note} className="shop-fact-chip">
                  {note}
                </span>
              ))}
            </div>
          </div>
        ) : null}

        {shops.length > 0 ? (
          <div className="detail-subsection">
            <h3 className="detail-subsection__title">Where to find it</h3>
            <div className="catalog-item-list">
              {shops.map((link) => {
                const price = formatPriceCents(link.bag_price_cents, link.currency);
                return (
                  <div key={link.shop_id} className="catalog-item-row">
                    <div className="catalog-item-row__top">
                      <div className="catalog-item-row__main">
                        <Link to={`/shops/${link.shop_id}`} className="catalog-item-row__title">
                          {link.shop_name || link.shop_id}
                        </Link>
                        <div className="detail-chip-list">
                          {link.shop_city ? (
                            <span className="detail-muted">{link.shop_city}</span>
                          ) : null}
                          <span className="shop-fact-chip">
                            {SHOP_BEAN_AVAILABILITY_LABELS[link.availability]}
                          </span>
                          {link.bag_size_grams ? (
                            <span className="shop-fact-chip">{link.bag_size_grams}g</span>
                          ) : null}
                          {price ? <span className="shop-fact-chip">{price}</span> : null}
                        </div>
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        ) : null}
      </section>

      <PhotoGallery
        targetType="bean"
        targetId={bean.id}
        targetName={bean.name}
        categories={BEAN_PHOTO_CATEGORIES}
        defaultCategory="bean_bag"
        invalidateKeys={[beanKeys.detail(bean.id)]}
        photos={detail.photos ?? []}
        currentUser={currentUser}
        isMultiUser={isMultiUser}
      />

      <PrivateNotePanel
        targetType="bean"
        targetId={bean.id}
        existingNote={detail.my_note}
        invalidateKeys={[beanKeys.detail(bean.id)]}
        placeholder="Private reminders (e.g. your best grind click setting or resting time)."
      />

      <section className="detail-section detail-section--reviews" aria-labelledby="bean-reviews-h">
        <header className="detail-section__header">
          <div>
            <p className="detail-eyebrow">Subjective perspectives · Personal notes &amp; recipes</p>
            <h2 id="bean-reviews-h" className="detail-section__title">
              {isMultiUser ? "Bean reviews & brew notes" : "Your review & brew notes"}
            </h2>
          </div>
        </header>

        {isMultiUser && detail.review_summary && detail.review_summary.review_count > 0 ? (
          <BeanCommunitySummary summary={detail.review_summary} />
        ) : null}

        <div className="detail-subsection">
          <BeanReviewForm
            beanId={bean.id}
            existingReview={detail.my_review}
            isMultiUser={isMultiUser}
          />
        </div>

        {isMultiUser ? (
          <div className="detail-subsection">
            <h3 className="detail-subsection__title">Other reviews</h3>
            {reviewsQuery.isLoading ? (
              <p className="detail-muted">Loading reviews…</p>
            ) : reviewsQuery.isError ? (
              <Notice tone="error">Unable to load reviews: {reviewsQuery.error.message}</Notice>
            ) : otherReviews.length === 0 ? (
              <p className="detail-muted">No reviews from other members yet.</p>
            ) : (
              <div className="other-reviews-list">
                {otherReviews.map((review) => {
                  const chips = collectBeanReviewChips(review);
                  return (
                    <article key={review.id} className="other-review-card">
                      <span className="detail-muted">
                        Updated {new Date(review.updated_at).toLocaleDateString()}
                      </span>
                      {chips.length > 0 ? (
                        <div className="detail-chip-list">
                          {chips.map((c) => (
                            <span key={c} className="shop-fact-chip">
                              {c}
                            </span>
                          ))}
                        </div>
                      ) : null}
                      {(review.personal_tasting_notes?.length ?? 0) > 0 ? (
                        <p className="other-review-card__note">
                          <strong>Personal notes:</strong> {review.personal_tasting_notes!.join(", ")}
                        </p>
                      ) : null}
                      {review.recipe_notes?.trim() ? (
                        <p className="other-review-card__note">
                          <strong>Recipe:</strong> {review.recipe_notes.trim()}
                        </p>
                      ) : null}
                      {review.body?.trim() ? (
                        <p className="other-review-card__body">{review.body.trim()}</p>
                      ) : null}
                    </article>
                  );
                })}
              </div>
            )}
          </div>
        ) : null}
      </section>
    </div>
  );
}
