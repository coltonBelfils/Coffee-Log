import type { ShopReviewSummary } from "../api/client";

const noCounts = { low: 0, medium: 0, high: 0 };
const noVerdicts = { negative: 0, positive: 0 };

/** A summary with nothing rated yet; spread it and override what a test cares about. */
export const emptyShopSummary: ShopReviewSummary = {
  review_count: 0,
  visit_count: 0,
  overall_rating: noCounts,
  coffee_quality: noCounts,
  atmosphere: noCounts,
  seating_comfort: noCounts,
  workability: noCounts,
  service: noCounts,
  value: noCounts,
  food_and_menu: noCounts,
  would_return: noVerdicts,
  worth_a_detour: noVerdicts,
  noise_level: noCounts,
  seating_availability: noCounts,
  wifi_reliability: noCounts,
  observations_by_time_of_day: null,
};
