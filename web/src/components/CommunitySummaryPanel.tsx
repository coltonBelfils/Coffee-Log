import { useId, type ReactNode } from "react";
import type {
  BeanReviewSummary,
  BinaryCounts,
  CoarseCounts,
  MenuItemReviewSummary,
  ObservationsByTimeOfDay,
  ObservationSummary,
  ShopReviewSummary,
} from "../api/client";
import {
  BEAN_BINARY_SCALES,
  BEAN_COARSE_SCALES,
  MENU_ITEM_BINARY_SCALES,
  MENU_ITEM_COARSE_SCALES,
  SHOP_BINARY_SCALES,
  SHOP_COARSE_SCALES,
  summarizeBinaryCounts,
  summarizeCoarseMode,
  type CoarseScaleLabels,
} from "../config/ratings";
import { Distribution } from "./ui/Distribution";
import "./CommunitySummaryPanel.css";

const TIMES_OF_DAY = [
  { key: "morning", label: "Morning" },
  { key: "afternoon", label: "Afternoon" },
  { key: "evening", label: "Evening" },
] as const;

const TIME_COLUMNS = [
  { key: "noise_level", label: "Noise" },
  { key: "seating_availability", label: "Seating" },
  { key: "wifi_reliability", label: "Wi-Fi" },
] as const;

function plural(count: number, noun: string): string {
  return `${count} ${noun}${count === 1 ? "" : "s"}`;
}

function coarse(
  counts: CoarseCounts | undefined,
  scale: { label: string; labels: CoarseScaleLabels },
): ReactNode {
  const summary = summarizeCoarseMode(counts, scale.labels);
  if (!counts || !summary) {
    return null;
  }
  return (
    <Distribution
      key={scale.label}
      label={scale.label}
      headline={summary.modeLabel}
      breakdown={summary.breakdown}
      counts={[counts.low, counts.medium, counts.high]}
    />
  );
}

function binary(counts: BinaryCounts | undefined, scale: { label: string }): ReactNode {
  const summary = summarizeBinaryCounts(counts);
  if (!counts || !summary) {
    return null;
  }
  return (
    <Distribution
      key={scale.label}
      label={scale.label}
      headline={summary.text}
      counts={[counts.negative, counts.positive]}
    />
  );
}

function DistributionGroup({ title, rows }: { title: string; rows: ReactNode[] }) {
  const titleId = useId();
  const present = rows.filter(Boolean);
  if (present.length === 0) {
    return null;
  }
  return (
    <div className="community-group" role="group" aria-labelledby={titleId}>
      <h4 id={titleId} className="review-subgroup__title">
        {title}
      </h4>
      <div className="community-grid">{present}</div>
    </div>
  );
}

function TimeOfDayCell({ counts, labels }: { counts: CoarseCounts; labels: CoarseScaleLabels }) {
  const summary = summarizeCoarseMode(counts, labels);
  if (!summary) {
    return (
      <td>
        <span aria-hidden="true">–</span>
        <span className="sr-only">Not recorded</span>
      </td>
    );
  }
  return (
    <td>
      <span className="community-times__value">{summary.topLabel ?? "Mixed"}</span>
      <span className="detail-muted">
        {summary.topLabel
          ? `${summary.modeCount} of ${summary.total}`
          : plural(summary.total, "report")}
      </span>
    </td>
  );
}

function TimeOfDayTable({ times }: { times: ObservationsByTimeOfDay }) {
  const observed = TIMES_OF_DAY.map((time) => ({
    ...time,
    observations: times[time.key] as ObservationSummary,
  })).filter((time) => time.observations.visit_count > 0);
  if (observed.length === 0) {
    return null;
  }
  return (
    <div className="community-times-section">
      <table className="community-times">
        <caption>
          <span className="review-subgroup__title">By time of day</span>
          <span className="detail-muted">
            From visits, in the shop's local time. Afternoon starts at noon, evening at 5pm.
          </span>
        </caption>
        <thead>
          <tr>
            <td />
            {TIME_COLUMNS.map((column) => (
              <th key={column.key} scope="col">
                {column.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {observed.map((time) => (
            <tr key={time.key}>
              <th scope="row">
                {time.label}{" "}
                <span className="detail-muted">{plural(time.observations.visit_count, "visit")}</span>
              </th>
              {TIME_COLUMNS.map((column) => (
                <TimeOfDayCell
                  key={column.key}
                  counts={time.observations[column.key]}
                  labels={SHOP_COARSE_SCALES[column.key].labels}
                />
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** What all members think of a shop, with ratings kept apart from observed conditions. */
export function CommunitySummaryPanel({ summary }: { summary: ShopReviewSummary }) {
  const ratings = [
    coarse(summary.overall_rating, SHOP_COARSE_SCALES.overall_rating),
    coarse(summary.coffee_quality, SHOP_COARSE_SCALES.coffee_quality),
    binary(summary.would_return, SHOP_BINARY_SCALES.would_return),
    binary(summary.worth_a_detour, SHOP_BINARY_SCALES.worth_a_detour),
  ];
  const moreRatings = [
    coarse(summary.atmosphere, SHOP_COARSE_SCALES.atmosphere),
    coarse(summary.seating_comfort, SHOP_COARSE_SCALES.seating_comfort),
    coarse(summary.workability, SHOP_COARSE_SCALES.workability),
    coarse(summary.service, SHOP_COARSE_SCALES.service),
    coarse(summary.value, SHOP_COARSE_SCALES.value),
    coarse(summary.food_and_menu, SHOP_COARSE_SCALES.food_and_menu),
  ].filter(Boolean);
  const observations = [
    coarse(summary.noise_level, SHOP_COARSE_SCALES.noise_level),
    coarse(summary.seating_availability, SHOP_COARSE_SCALES.seating_availability),
    coarse(summary.wifi_reliability, SHOP_COARSE_SCALES.wifi_reliability),
  ];
  const hasRatings = ratings.some(Boolean) || moreRatings.length > 0;

  return (
    <div className="detail-subsection community-summary">
      <div className="detail-subsection__header">
        <h3 className="detail-subsection__title">Community summary &amp; observations</h3>
        <span className="detail-muted">
          {plural(summary.review_count, "review")} · {plural(summary.visit_count, "visit")}
        </span>
      </div>

      {hasRatings ? (
        <>
          <DistributionGroup title="Ratings" rows={ratings} />
          {moreRatings.length > 0 ? (
            <details className="community-more">
              <summary>More ratings</summary>
              <div className="community-grid">{moreRatings}</div>
            </details>
          ) : null}
        </>
      ) : (
        <p className="detail-muted">No public ratings recorded yet.</p>
      )}

      <DistributionGroup title="Observed conditions" rows={observations} />
      {summary.observations_by_time_of_day ? (
        <TimeOfDayTable times={summary.observations_by_time_of_day} />
      ) : null}
    </div>
  );
}

/** What all members think of a bean, with verdicts kept apart from how it tastes. */
export function BeanCommunitySummary({ summary }: { summary: BeanReviewSummary }) {
  return (
    <div className="detail-subsection community-summary">
      <div className="detail-subsection__header">
        <h3 className="detail-subsection__title">Community summary</h3>
        <span className="detail-muted">{plural(summary.review_count, "review")}</span>
      </div>
      <DistributionGroup
        title="Ratings"
        rows={[
          coarse(summary.overall_rating, BEAN_COARSE_SCALES.overall_rating),
          binary(summary.would_buy_again, BEAN_BINARY_SCALES.would_buy_again),
        ]}
      />
      <DistributionGroup
        title="Taste profile"
        rows={[
          coarse(summary.sensory_acidity, BEAN_COARSE_SCALES.sensory_acidity),
          coarse(summary.sensory_sweetness, BEAN_COARSE_SCALES.sensory_sweetness),
          coarse(summary.sensory_body, BEAN_COARSE_SCALES.sensory_body),
          coarse(summary.sensory_clarity, BEAN_COARSE_SCALES.sensory_clarity),
        ]}
      />
    </div>
  );
}

/** What all members think of one menu item. */
export function MenuItemCommunitySummary({ summary }: { summary: MenuItemReviewSummary }) {
  return (
    <div className="menu-summary-box">
      <DistributionGroup
        title={`Community summary (${plural(summary.review_count, "review")})`}
        rows={[
          coarse(summary.rating, MENU_ITEM_COARSE_SCALES.rating),
          binary(summary.would_order_again, MENU_ITEM_BINARY_SCALES.would_order_again),
        ]}
      />
    </div>
  );
}
