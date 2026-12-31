import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import type { ShopHoursInterval } from "../api/client";
import {
  draftToIntervals,
  HoursEditor,
  hoursIntervalsEqual,
  intervalsToDraft,
  type HoursDraftInterval,
} from "./HoursEditor";

function Harness({
  initialIntervals = [],
  initialNote = "",
}: {
  initialIntervals?: ShopHoursInterval[];
  initialNote?: string;
}) {
  const [draft, setDraft] = useState<HoursDraftInterval[]>(() =>
    intervalsToDraft(initialIntervals),
  );
  const [note, setNote] = useState(initialNote);
  return (
    <HoursEditor
      value={draft}
      onChange={setDraft}
      specialHoursNote={note}
      onSpecialHoursNoteChange={setNote}
    />
  );
}

describe("HoursEditor helpers", () => {
  it("round-trips normal, split, overnight, midnight, and 24-hour intervals", () => {
    const input: ShopHoursInterval[] = [
      { day_of_week: 0, open_minute: 0, close_minute: 1440 },
      { day_of_week: 1, open_minute: 420, close_minute: 660 },
      { day_of_week: 1, open_minute: 780, close_minute: 1080 },
      { day_of_week: 3, open_minute: 480, close_minute: 1440 },
      { day_of_week: 5, open_minute: 1080, close_minute: 1560 },
    ];

    const draft = intervalsToDraft(input);
    expect(draft).toHaveLength(5);
    expect(draft[0]).toMatchObject({
      day_of_week: 0,
      openTime: "00:00",
      closeTime: "00:00",
      nextDay: true,
    });
    expect(draft[3]).toMatchObject({
      day_of_week: 3,
      openTime: "08:00",
      closeTime: "00:00",
      nextDay: true,
    });
    expect(draft[4]).toMatchObject({
      day_of_week: 5,
      openTime: "18:00",
      closeTime: "02:00",
      nextDay: true,
    });

    const result = draftToIntervals(draft);
    expect(result.hasErrors).toBe(false);
    expect(hoursIntervalsEqual(result.intervals, input)).toBe(true);
  });

  it("rejects close <= open without nextDay and overlapping shifts on the same day", () => {
    const badRange = draftToIntervals([
      { id: "a", day_of_week: 1, openTime: "18:00", closeTime: "02:00", nextDay: false },
    ]);
    expect(badRange.hasErrors).toBe(true);
    expect(badRange.errors.intervalErrors.a).toMatch(/Next day/);

    const overlap = draftToIntervals([
      { id: "a", day_of_week: 2, openTime: "08:00", closeTime: "13:00", nextDay: false },
      { id: "b", day_of_week: 2, openTime: "12:00", closeTime: "17:00", nextDay: false },
    ]);
    expect(overlap.hasErrors).toBe(true);
    expect(overlap.errors.dayErrors[2]).toMatch(/Tuesday overlap/);
  });

  it("compares intervals independent of order", () => {
    expect(
      hoursIntervalsEqual(
        [
          { day_of_week: 2, open_minute: 420, close_minute: 1020 },
          { day_of_week: 1, open_minute: 420, close_minute: 1020 },
        ],
        [
          { day_of_week: 1, open_minute: 420, close_minute: 1020 },
          { day_of_week: 2, open_minute: 420, close_minute: 1020 },
        ],
      ),
    ).toBe(true);
    expect(
      hoursIntervalsEqual(
        [{ day_of_week: 1, open_minute: 420, close_minute: 1020 }],
        [{ day_of_week: 1, open_minute: 420, close_minute: 1080 }],
      ),
    ).toBe(false);
  });
});

describe("HoursEditor component", () => {
  it("supports adding hours, split shifts, overnight toggle, 24 hours, copy to all days, and special note", () => {
    render(<Harness />);

    const addButtons = screen.getAllByRole("button", { name: "+ Add hours" });
    // Monday is first in WEEKDAY_ORDER.
    fireEvent.click(addButtons[0]!);
    expect(screen.getByLabelText("Monday shift 1 open time")).toHaveValue("07:00");
    expect(screen.getByLabelText("Monday shift 1 close time")).toHaveValue("17:00");
    expect(screen.getByText("7:00 AM – 5:00 PM")).toBeInTheDocument();

    // Add second split shift on Monday.
    fireEvent.click(screen.getByRole("button", { name: "+ Add shift" }));
    expect(screen.getByLabelText("Monday shift 2 open time")).toBeInTheDocument();

    // Switch shift 2 to overnight closing (18:00 -> 02:00 next day).
    fireEvent.change(screen.getByLabelText("Monday shift 2 open time"), {
      target: { value: "18:00" },
    });
    fireEvent.change(screen.getByLabelText("Monday shift 2 close time"), {
      target: { value: "02:00" },
    });
    expect(screen.getByRole("alert")).toHaveTextContent(/Next day/);

    fireEvent.click(screen.getByRole("button", { name: "Monday shift 2 closes next day" }));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.getByText("6:00 PM – 2:00 AM (next day)")).toBeInTheDocument();

    // Copy Monday's split+overnight shifts to all 7 days.
    fireEvent.click(screen.getByRole("button", { name: "Copy to all days" }));
    expect(screen.getAllByText("6:00 PM – 2:00 AM (next day)")).toHaveLength(7);

    // Set Sunday to 24 hours.
    const twentyFourButtons = screen.getAllByRole("button", { name: "24 hours" });
    fireEvent.click(twentyFourButtons[6]!);
    expect(screen.getByText("Open 24 hours")).toBeInTheDocument();

    // Edit special hours note.
    const noteInput = screen.getByLabelText("Special hours note (optional)");
    fireEvent.change(noteInput, { target: { value: "Closed Thanksgiving" } });
    expect(noteInput).toHaveValue("Closed Thanksgiving");
  });
});
