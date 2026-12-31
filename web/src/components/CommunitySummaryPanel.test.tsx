import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { ObservationSummary } from "../api/client";
import { emptyShopSummary } from "../test/fixtures";
import { BeanCommunitySummary, CommunitySummaryPanel } from "./CommunitySummaryPanel";

const none = { low: 0, medium: 0, high: 0 };
const noVisits: ObservationSummary = {
  visit_count: 0,
  noise_level: none,
  seating_availability: none,
  wifi_reliability: none,
};

function segmentWidths(label: string): string[] {
  const row = screen.getByText(label).closest(".distribution")!;
  return Array.from(row.querySelectorAll("rect")).map((r) => r.getAttribute("width") ?? "");
}

describe("CommunitySummaryPanel", () => {
  it("draws each rating in proportion and states the counts in words", () => {
    render(
      <CommunitySummaryPanel
        summary={{
          ...emptyShopSummary,
          review_count: 4,
          visit_count: 1,
          overall_rating: { low: 1, medium: 0, high: 3 },
          would_return: { negative: 1, positive: 1 },
        }}
      />,
    );

    expect(screen.getByText("4 reviews · 1 visit")).toBeInTheDocument();
    expect(screen.getByText("Good (3 of 4)")).toBeInTheDocument();
    expect(screen.getByText("Bad 1 · Medium 0 · Good 3")).toBeInTheDocument();
    expect(segmentWidths("Overall")).toEqual(["25%", "75%"]);
    expect(screen.getByText("1 Yes · 1 No")).toBeInTheDocument();
    expect(segmentWidths("Would return")).toEqual(["50%", "50%"]);
  });

  it("does not pick a winner when the top answers tie", () => {
    render(
      <CommunitySummaryPanel
        summary={{
          ...emptyShopSummary,
          review_count: 2,
          overall_rating: { low: 1, medium: 0, high: 1 },
        }}
      />,
    );
    expect(screen.getByText("Mixed")).toBeInTheDocument();
    expect(screen.queryByText(/^Bad \(1 of 2\)/)).not.toBeInTheDocument();
  });

  it("keeps observed conditions apart from ratings", () => {
    render(
      <CommunitySummaryPanel
        summary={{
          ...emptyShopSummary,
          review_count: 1,
          coffee_quality: { low: 0, medium: 0, high: 1 },
          noise_level: { low: 0, medium: 3, high: 1 },
        }}
      />,
    );
    const ratings = screen.getByRole("group", { name: "Ratings" });
    const observations = screen.getByRole("group", { name: "Observed conditions" });
    expect(within(ratings).getByText("Coffee quality")).toBeInTheDocument();
    expect(within(ratings).queryByText("Noise level")).not.toBeInTheDocument();
    expect(within(observations).getByText("Moderate (3 of 4)")).toBeInTheDocument();
  });

  it("tucks secondary ratings behind a disclosure", () => {
    render(
      <CommunitySummaryPanel
        summary={{
          ...emptyShopSummary,
          review_count: 1,
          overall_rating: { low: 0, medium: 0, high: 1 },
          service: { low: 0, medium: 0, high: 1 },
        }}
      />,
    );
    const more = screen.getByText("More ratings").closest("details")!;
    expect(more).not.toHaveAttribute("open");
    expect(within(more).getByText("Service")).toBeInTheDocument();
    expect(within(more).queryByText("Value")).not.toBeInTheDocument();
  });

  it("compares times of day, leaving out times nobody has observed", () => {
    render(
      <CommunitySummaryPanel
        summary={{
          ...emptyShopSummary,
          visit_count: 3,
          noise_level: { low: 2, medium: 0, high: 1 },
          observations_by_time_of_day: {
            morning: { ...noVisits, visit_count: 2, noise_level: { low: 2, medium: 0, high: 0 } },
            afternoon: noVisits,
            evening: { ...noVisits, visit_count: 1, noise_level: { low: 0, medium: 0, high: 1 } },
          },
        }}
      />,
    );
    const table = screen.getByRole("table", { name: /By time of day/ });
    const morning = within(table).getByRole("row", { name: /^Morning/ });
    expect(within(morning).getByText("Quiet")).toBeInTheDocument();
    expect(within(morning).getByText("2 of 2")).toBeInTheDocument();
    expect(within(within(table).getByRole("row", { name: /^Evening/ })).getByText("Loud")).toBeInTheDocument();
    expect(within(table).queryByRole("row", { name: /^Afternoon/ })).not.toBeInTheDocument();
  });

  it("leaves the time table out when there is nothing in it", () => {
    render(
      <CommunitySummaryPanel
        summary={{
          ...emptyShopSummary,
          observations_by_time_of_day: { morning: noVisits, afternoon: noVisits, evening: noVisits },
        }}
      />,
    );
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
    expect(screen.getByText("No public ratings recorded yet.")).toBeInTheDocument();
  });
});

describe("BeanCommunitySummary", () => {
  it("separates verdicts from taste profile", () => {
    render(
      <BeanCommunitySummary
        summary={{
          review_count: 2,
          overall_rating: { low: 0, medium: 0, high: 2 },
          sensory_acidity: { low: 0, medium: 1, high: 1 },
        }}
      />,
    );
    expect(within(screen.getByRole("group", { name: "Ratings" })).getByText("Good (2 of 2)")).toBeInTheDocument();
    expect(within(screen.getByRole("group", { name: "Taste profile" })).getByText("Acidity")).toBeInTheDocument();
  });
});
