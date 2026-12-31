import type { BinaryCounts, BinaryRating, CoarseCounts, CoarseRating } from "../api/client";

export type CoarseScaleLabels = readonly [string, string, string];

/**
 * Exact ADR-0003 rating scale definitions (docs/adr/0003-rating-scales.md).
 * Only nullable binary (false / null / true) and 3-level coarse (1 / 2 / 3 / null)
 * scales are permitted — never 1-5 or decimal scores.
 */
export const SHOP_COARSE_SCALES = {
  overall_rating: {
    label: "Overall",
    labels: ["Bad", "Medium", "Good"] as const,
  },
  coffee_quality: {
    label: "Coffee quality",
    labels: ["Bad", "Medium", "Good"] as const,
  },
  atmosphere: {
    label: "Atmosphere",
    labels: ["Off", "Pleasant", "Special"] as const,
  },
  seating_comfort: {
    label: "Seating comfort",
    labels: ["Poor", "Fine", "Great"] as const,
  },
  workability: {
    label: "Workability",
    labels: ["Not for work", "Passable", "Great for work"] as const,
  },
  service: {
    label: "Service",
    labels: ["Rough", "Fine", "Warm"] as const,
  },
  value: {
    label: "Value",
    labels: ["Overpriced", "Fair", "Great value"] as const,
  },
  food_and_menu: {
    label: "Food & menu",
    labels: ["Weak", "Solid", "Standout"] as const,
  },
  noise_level: {
    label: "Noise level",
    labels: ["Quiet", "Moderate", "Loud"] as const,
  },
  seating_availability: {
    label: "Seating availability",
    labels: ["Scarce", "Moderate", "Easy"] as const,
  },
  wifi_reliability: {
    label: "Wi-Fi reliability",
    labels: ["Unreliable", "Fine", "Fast"] as const,
  },
} as const satisfies Record<string, { label: string; labels: CoarseScaleLabels }>;

export const SHOP_BINARY_SCALES = {
  would_return: {
    label: "Would return",
    negativeLabel: "No",
    positiveLabel: "Yes",
  },
  worth_a_detour: {
    label: "Worth a detour",
    negativeLabel: "No",
    positiveLabel: "Yes",
  },
} as const;

export const BEAN_COARSE_SCALES = {
  overall_rating: {
    label: "Overall",
    labels: ["Bad", "Medium", "Good"] as const,
  },
  sensory_acidity: {
    label: "Acidity",
    labels: ["Low", "Medium", "High"] as const,
  },
  sensory_sweetness: {
    label: "Sweetness",
    labels: ["Low", "Medium", "High"] as const,
  },
  sensory_body: {
    label: "Body",
    labels: ["Low", "Medium", "High"] as const,
  },
  sensory_clarity: {
    label: "Clarity",
    labels: ["Low", "Medium", "High"] as const,
  },
} as const satisfies Record<string, { label: string; labels: CoarseScaleLabels }>;

export const BEAN_BINARY_SCALES = {
  would_buy_again: {
    label: "Would buy again",
    negativeLabel: "No",
    positiveLabel: "Yes",
  },
} as const;

export const MENU_ITEM_COARSE_SCALES = {
  rating: {
    label: "Rating",
    labels: ["Bad (Skip)", "Medium (Good)", "Good (Must-order)"] as const,
  },
} as const satisfies Record<string, { label: string; labels: CoarseScaleLabels }>;

export const MENU_ITEM_BINARY_SCALES = {
  would_order_again: {
    label: "Would order again",
    negativeLabel: "No",
    positiveLabel: "Yes",
  },
} as const;

export function formatCoarseValue(
  value: CoarseRating | undefined,
  labels: CoarseScaleLabels,
): string | null {
  if (value === 1) {
    return labels[0];
  }
  if (value === 2) {
    return labels[1];
  }
  if (value === 3) {
    return labels[2];
  }
  return null;
}

export function formatBinaryValue(
  value: BinaryRating | undefined,
  positiveLabel = "Yes",
  negativeLabel = "No",
): string | null {
  if (value === true) {
    return positiveLabel;
  }
  if (value === false) {
    return negativeLabel;
  }
  return null;
}

export interface CoarseModeSummary {
  total: number;
  /** The most common answer, or null when the top answers tie. */
  topLabel: string | null;
  modeCount: number;
  /** Ready-made headline: "Good (3 of 4)", or "Mixed" on a tie. */
  modeLabel: string;
  breakdown: string;
}

export function summarizeCoarseMode(
  counts: CoarseCounts | undefined,
  labels: CoarseScaleLabels,
): CoarseModeSummary | null {
  if (!counts) {
    return null;
  }
  const { low, medium, high } = counts;
  const total = low + medium + high;
  if (total === 0) {
    return null;
  }

  const buckets = [low, medium, high];
  const modeCount = Math.max(...buckets);
  const isTie = buckets.filter((count) => count === modeCount).length > 1;
  const topLabel = isTie ? null : labels[buckets.indexOf(modeCount) as 0 | 1 | 2];

  const breakdown = `${labels[0]} ${low} · ${labels[1]} ${medium} · ${labels[2]} ${high}`;
  return {
    total,
    topLabel,
    modeCount,
    modeLabel: topLabel ? `${topLabel} (${modeCount} of ${total})` : "Mixed",
    breakdown,
  };
}

export function summarizeBinaryCounts(
  counts: BinaryCounts | undefined,
  positiveLabel = "Yes",
  negativeLabel = "No",
): { total: number; text: string } | null {
  if (!counts) {
    return null;
  }
  const { positive, negative } = counts;
  const total = positive + negative;
  if (total === 0) {
    return null;
  }
  return {
    total,
    text: `${positive} ${positiveLabel} · ${negative} ${negativeLabel}`,
  };
}
