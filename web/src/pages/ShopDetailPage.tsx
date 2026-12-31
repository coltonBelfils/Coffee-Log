import { Link, useParams } from "react-router-dom";
import { ApiProblemError, type ShopReview, type User } from "../api/client";
import { CommunitySummaryPanel } from "../components/CommunitySummaryPanel";
import { PhotoGallery } from "../components/PhotoGallery";
import { PrivateNotePanel } from "../components/PrivateNotePanel";
import { ReviewByline } from "../components/ReviewByline";
import { SaveToListControl } from "../components/SaveToListControl";
import { ShopBeansSection } from "../components/ShopBeansSection";
import { ShopFactsSection } from "../components/ShopFactsSection";
import { ShopMenuSection } from "../components/ShopMenuSection";
import { ShopReviewForm } from "../components/ShopReviewForm";
import { ShopVisitsSection } from "../components/ShopVisitsSection";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { SkeletonDetail } from "../components/ui/Skeleton";
import {
  formatBinaryValue,
  formatCoarseValue,
  SHOP_COARSE_SCALES,
} from "../config/ratings";
import { useAuthStatus } from "../state/auth";
import { isNoteWithheld } from "../state/notes";
import {
  formatOpenStatus,
  formatShopLocation,
  shopKeys,
  STAY_FORMAT_LABELS,
  useShopDetailQuery,
  useShopReviewsQuery,
} from "../state/shops";
import "./ExplorePage.css";
import "./ShopDetailPage.css";

export interface ShopDetailPageProps {
  currentUser?: User | null;
  userCount?: number;
}

function collectReviewChips(review: ShopReview): string[] {
  const chips: string[] = [];
  const overall = formatCoarseValue(review.overall_rating, SHOP_COARSE_SCALES.overall_rating.labels);
  if (overall) {
    chips.push(`Overall: ${overall}`);
  }
  const coffee = formatCoarseValue(review.coffee_quality, SHOP_COARSE_SCALES.coffee_quality.labels);
  if (coffee) {
    chips.push(`Coffee: ${coffee}`);
  }
  const wouldReturn = formatBinaryValue(review.would_return);
  if (wouldReturn) {
    chips.push(`Would return: ${wouldReturn}`);
  }
  const detour = formatBinaryValue(review.worth_a_detour);
  if (detour) {
    chips.push(`Worth a detour: ${detour}`);
  }
  const noise = formatCoarseValue(review.noise_level, SHOP_COARSE_SCALES.noise_level.labels);
  if (noise) {
    chips.push(`Noise: ${noise}`);
  }
  const seatingAvail = formatCoarseValue(
    review.seating_availability,
    SHOP_COARSE_SCALES.seating_availability.labels,
  );
  if (seatingAvail) {
    chips.push(`Seating availability: ${seatingAvail}`);
  }
  const wifi = formatCoarseValue(
    review.wifi_reliability,
    SHOP_COARSE_SCALES.wifi_reliability.labels,
  );
  if (wifi) {
    chips.push(`Wi-Fi reliability: ${wifi}`);
  }
  return chips;
}

export function ShopDetailPage({ currentUser, userCount }: ShopDetailPageProps) {
  const { shopId } = useParams<{ shopId: string }>();
  const authStatusQuery = useAuthStatus();
  const effectiveUserCount = userCount ?? authStatusQuery.data?.user_count ?? 1;
  const isMultiUser = effectiveUserCount > 1;

  const detailQuery = useShopDetailQuery(shopId);
  const reviewsQuery = useShopReviewsQuery(shopId, isMultiUser && detailQuery.isSuccess);

  if (detailQuery.isLoading) {
    return (
      <div className="shop-detail-page">
        <Link to="/" className="detail-back-link">
          ← Explore
        </Link>
        <p className="detail-loading sr-only">Loading shop…</p>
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
          <Link to="/" className="detail-back-link">
            ← Explore
          </Link>
          <Card
            title="Shop not found"
            description="This coffee shop may have been removed or the link may be incorrect."
          >
            <div>
              <Link to="/" className="ui-button ui-button--secondary">
                Back to Explore
              </Link>
            </div>
          </Card>
        </div>
      );
    }

    return (
      <div className="shop-detail-page">
        <Link to="/" className="detail-back-link">
          ← Explore
        </Link>
        <Notice tone="error">
          Unable to load shop: {detailQuery.error.message}
        </Notice>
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

  const { shop } = detail;
  const openStatus = formatOpenStatus(shop);
  const location = formatShopLocation(shop);
  const otherReviews = (reviewsQuery.data?.items ?? []).filter(
    (review) => review.user_id !== currentUser?.id,
  );

  return (
    <div className="shop-detail-page">
      <Link to="/" className="detail-back-link">
        ← Explore
      </Link>

      <header className="detail-header">
        <div className="detail-header__main">
          <h1 className="page-title">{shop.name}</h1>
          {shop.brand_group?.trim() || location ? (
            <p className="page-subtitle">
              {[shop.brand_group?.trim(), location].filter(Boolean).join(" · ")}
            </p>
          ) : null}
          <div className="detail-header__pills">
            <span className={`shop-pill shop-pill--${openStatus.tone}`}>{openStatus.label}</span>
            {shop.stay_format ? (
              <span className="shop-fact-chip">{STAY_FORMAT_LABELS[shop.stay_format]}</span>
            ) : null}
          </div>
        </div>
        <div className="detail-header__actions">
          <SaveToListControl
            targetType="shop"
            targetId={shop.id}
            targetName={shop.name}
            currentUser={currentUser}
            isMultiUser={isMultiUser}
          />
          <Link to={`/shops/${shop.id}/edit`} className="ui-button ui-button--secondary">
            Edit facts
          </Link>
        </div>
      </header>

      <ShopFactsSection shop={shop} roaster={detail.roaster} isMultiUser={isMultiUser} />

      <ShopBeansSection shopId={shop.id} />

      <ShopMenuSection shopId={shop.id} currentUser={currentUser} isMultiUser={isMultiUser} />

      <PhotoGallery
        shopId={shop.id}
        shopName={shop.name}
        photos={detail.photos ?? []}
        currentUser={currentUser}
        isMultiUser={isMultiUser}
      />

      <PrivateNotePanel
        targetType="shop"
        targetId={shop.id}
        existingNote={detail.my_note}
        withheld={isNoteWithheld(detail)}
        invalidateKeys={[shopKeys.detail(shop.id)]}
      />

      <section
        className="detail-section detail-section--reviews"
        aria-labelledby="shop-reviews-heading"
      >
        <header className="detail-section__header">
          <div>
            <p className="detail-eyebrow">Subjective perspectives · Opinions &amp; observations</p>
            <h2 id="shop-reviews-heading" className="detail-section__title">
              {isMultiUser ? "Reviews & observations" : "Your review & observations"}
            </h2>
          </div>
        </header>

        {isMultiUser && detail.review_summary ? (
          <CommunitySummaryPanel summary={detail.review_summary} />
        ) : null}

        <div className="detail-subsection">
          <ShopReviewForm
            shopId={shop.id}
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
              <Notice tone="error">
                Unable to load other reviews: {reviewsQuery.error.message}
              </Notice>
            ) : otherReviews.length > 0 ? (
              <div className="other-reviews-list">
                {otherReviews.map((review) => {
                  const chips = collectReviewChips(review);
                  return (
                    <article key={review.id} className="other-review-card">
                      <ReviewByline
                        author={review.author_display_name}
                        updatedAt={review.updated_at}
                      />
                      {chips.length > 0 ? (
                        <div className="detail-chip-list">
                          {chips.map((chip) => (
                            <span key={chip} className="shop-fact-chip">
                              {chip}
                            </span>
                          ))}
                        </div>
                      ) : null}
                      {review.body?.trim() ? (
                        <p className="other-review-card__body">{review.body.trim()}</p>
                      ) : null}
                      {review.pros?.trim() ? (
                        <p className="other-review-card__note">
                          <strong>Pros:</strong> {review.pros.trim()}
                        </p>
                      ) : null}
                      {review.cons?.trim() ? (
                        <p className="other-review-card__note">
                          <strong>Cons:</strong> {review.cons.trim()}
                        </p>
                      ) : null}
                    </article>
                  );
                })}
              </div>
            ) : (
              <p className="detail-muted">No reviews from other members yet.</p>
            )}
          </div>
        ) : null}
      </section>

      <ShopVisitsSection
        shopId={shop.id}
        shopTimezone={shop.timezone}
        currentUser={currentUser}
        isMultiUser={isMultiUser}
      />
    </div>
  );
}
