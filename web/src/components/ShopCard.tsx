import type { KeyboardEvent } from "react";
import { Link } from "react-router-dom";
import type { Shop, ShopReviewSummary } from "../api/client";
import { formatOpenStatus, formatShopLocation, STAY_FORMAT_LABELS } from "../state/shops";
import "../pages/ExplorePage.css";

export interface ShopCardProps {
  shop: Shop;
  selected?: boolean;
  reviewSummary?: ShopReviewSummary | null;
  onSelect?: (shop: Shop) => void;
}

const OUTLET_LABELS: Record<string, string> = {
  none: "No outlets",
  limited: "Limited outlets",
  plentiful: "Plentiful outlets",
};

const LAPTOP_LABELS: Record<string, string> = {
  welcomed: "Laptops welcomed",
  zones_only: "Laptop zones",
  weekdays_only: "Laptops weekdays",
  discouraged: "Laptops discouraged",
};

function collectFactLabels(shop: Shop): string[] {
  const labels: string[] = [];
  if (shop.stay_format) {
    labels.push(STAY_FORMAT_LABELS[shop.stay_format]);
  }
  const facts = shop.facts;
  if (!facts) {
    return labels;
  }
  if (facts.has_wifi === true) {
    labels.push("Wi-Fi");
  } else if (facts.has_wifi === false) {
    labels.push("No Wi-Fi");
  }
  if (facts.has_outdoor_seating === true) {
    labels.push("Outdoor seating");
  }
  if (facts.has_indoor_seating === true) {
    labels.push("Indoor seating");
  }
  if (facts.outlet_access && OUTLET_LABELS[facts.outlet_access]) {
    labels.push(OUTLET_LABELS[facts.outlet_access]!);
  }
  if (facts.laptop_policy && LAPTOP_LABELS[facts.laptop_policy]) {
    labels.push(LAPTOP_LABELS[facts.laptop_policy]!);
  }
  if (typeof facts.price_tier === "number" && facts.price_tier >= 1 && facts.price_tier <= 4) {
    labels.push("$".repeat(facts.price_tier));
  }
  return labels;
}

function formatReviewDigest(summary: ShopReviewSummary): string {
  const parts: string[] = [
    summary.review_count === 1 ? "1 review" : `${summary.review_count} reviews`,
  ];
  if (summary.would_return) {
    const { positive, negative } = summary.would_return;
    if (positive + negative > 0) {
      parts.push(`${positive} would return / ${negative} no`);
    }
  }
  if (summary.overall_rating) {
    const { low, medium, high } = summary.overall_rating;
    if (low + medium + high > 0) {
      parts.push(`Good ${high} · Med ${medium} · Bad ${low}`);
    }
  }
  return parts.join(" · ");
}

export function ShopCard({ shop, selected = false, reviewSummary, onSelect }: ShopCardProps) {
  const openStatus = formatOpenStatus(shop);
  const location = formatShopLocation(shop);
  const factLabels = collectFactLabels(shop);

  function handleCardClick() {
    onSelect?.(shop);
  }

  function handleCardKeyDown(e: KeyboardEvent<HTMLElement>) {
    if (!onSelect || e.target !== e.currentTarget) {
      return;
    }
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      onSelect(shop);
    }
  }

  return (
    <article
      className={`shop-card${selected ? " shop-card--selected" : ""}`}
      aria-current={selected ? "true" : undefined}
      tabIndex={onSelect ? 0 : undefined}
      onClick={onSelect ? handleCardClick : undefined}
      onKeyDown={onSelect ? handleCardKeyDown : undefined}
    >
      <div className="shop-card__header">
        <div className="shop-card__title-group">
          <h2 className="shop-card__title">
            <Link
              to={`/shops/${shop.id}`}
              className="shop-card__link"
              onClick={(e) => e.stopPropagation()}
            >
              {shop.name}
            </Link>
          </h2>
          {location ? <p className="shop-card__location">{location}</p> : null}
        </div>
        <span className={`shop-pill shop-pill--${openStatus.tone}`}>{openStatus.label}</span>
      </div>

      {factLabels.length > 0 ? (
        <section className="shop-card__facts" aria-label="Facts">
          {factLabels.map((label) => (
            <span key={label} className="shop-fact-chip">
              {label}
            </span>
          ))}
        </section>
      ) : null}

      <footer className="shop-card__reviews" aria-label="Ratings and reviews">
        <span className="shop-card__review-text">
          {reviewSummary && reviewSummary.review_count > 0
            ? formatReviewDigest(reviewSummary)
            : "No ratings yet"}
        </span>
        <Link
          to={`/shops/${shop.id}`}
          className="shop-card__detail-link"
          onClick={(e) => e.stopPropagation()}
        >
          Reviews &amp; details
        </Link>
      </footer>
    </article>
  );
}
