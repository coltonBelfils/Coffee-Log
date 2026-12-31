import type { ShopHoursInterval } from "../api/client";
import { DAY_NAMES, formatHoursInterval, WEEKDAY_ORDER } from "../state/shops";
import { Button } from "./ui/Button";
import { Notice } from "./ui/Notice";
import { TextField } from "./ui/TextField";

export interface HoursDraftInterval {
  id: string;
  day_of_week: number;
  openTime: string;
  closeTime: string;
  nextDay: boolean;
}

export interface HoursValidationErrors {
  intervalErrors: Record<string, string>;
  dayErrors: Record<number, string>;
}

export interface HoursEditorProps {
  value: HoursDraftInterval[];
  onChange: (next: HoursDraftInterval[]) => void;
  specialHoursNote: string;
  onSpecialHoursNoteChange: (next: string) => void;
  serverError?: string;
}

let draftSeq = 0;

function createDraftId(): string {
  draftSeq += 1;
  return `hrs-${draftSeq}`;
}

export function minutesToTimeString(minute: number): string {
  const wrapped = ((Math.floor(minute) % 1440) + 1440) % 1440;
  const hour = Math.floor(wrapped / 60);
  const mins = wrapped % 60;
  return `${String(hour).padStart(2, "0")}:${String(mins).padStart(2, "0")}`;
}

export function timeStringToMinutes(value: string): number | null {
  const trimmed = value.trim();
  const match = /^(\d{2}):(\d{2})$/.exec(trimmed);
  if (!match) {
    return null;
  }
  const hour = Number(match[1]);
  const mins = Number(match[2]);
  if (!Number.isInteger(hour) || !Number.isInteger(mins)) {
    return null;
  }
  if (hour < 0 || hour > 23 || mins < 0 || mins > 59) {
    return null;
  }
  return hour * 60 + mins;
}

export function intervalsToDraft(intervals: ShopHoursInterval[] | undefined): HoursDraftInterval[] {
  const sorted = (intervals ?? [])
    .slice()
    .sort((a, b) => a.day_of_week - b.day_of_week || a.open_minute - b.open_minute);

  return sorted.map((iv) => ({
    id: createDraftId(),
    day_of_week: iv.day_of_week,
    openTime: minutesToTimeString(iv.open_minute),
    closeTime: iv.close_minute === 2880 ? "23:59" : minutesToTimeString(iv.close_minute),
    nextDay: iv.close_minute >= 1440,
  }));
}

export function draftToIntervals(draft: HoursDraftInterval[]): {
  intervals: ShopHoursInterval[];
  errors: HoursValidationErrors;
  hasErrors: boolean;
} {
  const intervalErrors: Record<string, string> = {};
  const dayErrors: Record<number, string> = {};
  const validIntervals: ShopHoursInterval[] = [];
  const byDay = new Map<number, ShopHoursInterval[]>();

  for (const row of draft) {
    if (!Number.isInteger(row.day_of_week) || row.day_of_week < 0 || row.day_of_week > 6) {
      intervalErrors[row.id] = "Choose a valid day of the week.";
      continue;
    }
    const openMin = timeStringToMinutes(row.openTime);
    const rawCloseMin = timeStringToMinutes(row.closeTime);
    if (openMin === null || rawCloseMin === null) {
      intervalErrors[row.id] = "Enter valid open and close times.";
      continue;
    }
    const closeMin = row.nextDay ? 1440 + rawCloseMin : rawCloseMin;
    if (closeMin <= openMin) {
      intervalErrors[row.id] =
        "Close time must be after open time (or enable Next day for overnight hours).";
      continue;
    }
    if (closeMin > 2880) {
      intervalErrors[row.id] = "Close time cannot exceed 24 hours past midnight.";
      continue;
    }

    const iv: ShopHoursInterval = {
      day_of_week: row.day_of_week,
      open_minute: openMin,
      close_minute: closeMin,
    };
    validIntervals.push(iv);
    const list = byDay.get(iv.day_of_week) ?? [];
    list.push(iv);
    byDay.set(iv.day_of_week, list);
  }

  for (const [day, list] of byDay.entries()) {
    list.sort((a, b) => a.open_minute - b.open_minute);
    for (let i = 1; i < list.length; i += 1) {
      if (list[i]!.open_minute < list[i - 1]!.close_minute) {
        dayErrors[day] = `Intervals on ${DAY_NAMES[day] ?? "this day"} overlap.`;
        break;
      }
    }
  }

  validIntervals.sort(
    (a, b) =>
      a.day_of_week - b.day_of_week ||
      a.open_minute - b.open_minute ||
      a.close_minute - b.close_minute,
  );

  return {
    intervals: validIntervals,
    errors: { intervalErrors, dayErrors },
    hasErrors: Object.keys(intervalErrors).length > 0 || Object.keys(dayErrors).length > 0,
  };
}

export function hoursIntervalsEqual(a: ShopHoursInterval[], b: ShopHoursInterval[]): boolean {
  if (a.length !== b.length) {
    return false;
  }
  const sortFn = (x: ShopHoursInterval, y: ShopHoursInterval) =>
    x.day_of_week - y.day_of_week ||
    x.open_minute - y.open_minute ||
    x.close_minute - y.close_minute;
  const sa = a.slice().sort(sortFn);
  const sb = b.slice().sort(sortFn);
  for (let i = 0; i < sa.length; i += 1) {
    const left = sa[i]!;
    const right = sb[i]!;
    if (
      left.day_of_week !== right.day_of_week ||
      left.open_minute !== right.open_minute ||
      left.close_minute !== right.close_minute
    ) {
      return false;
    }
  }
  return true;
}

function previewRow(row: HoursDraftInterval): string | null {
  const openMin = timeStringToMinutes(row.openTime);
  const rawCloseMin = timeStringToMinutes(row.closeTime);
  if (openMin === null || rawCloseMin === null) {
    return null;
  }
  const closeMin = row.nextDay ? 1440 + rawCloseMin : rawCloseMin;
  if (closeMin <= openMin || closeMin > 2880) {
    return null;
  }
  const iv: ShopHoursInterval = {
    day_of_week: row.day_of_week,
    open_minute: openMin,
    close_minute: closeMin,
  };
  if (openMin === 0 && closeMin === 1440) {
    return "Open 24 hours";
  }
  const formatted = formatHoursInterval(iv);
  return closeMin > 1440 ? `${formatted} (next day)` : formatted;
}

function suggestNextShift(existing: HoursDraftInterval[]): Omit<HoursDraftInterval, "id" | "day_of_week"> {
  if (existing.length === 0) {
    return { openTime: "07:00", closeTime: "17:00", nextDay: false };
  }
  const last = existing[existing.length - 1]!;
  const lastCloseRaw = timeStringToMinutes(last.closeTime);
  if (lastCloseRaw === null) {
    return { openTime: "13:00", closeTime: "17:00", nextDay: false };
  }
  const lastClose = last.nextDay ? 1440 + lastCloseRaw : lastCloseRaw;
  if (lastClose < 720) {
    return { openTime: "13:00", closeTime: "17:00", nextDay: false };
  }
  const start = Math.min(lastClose + 60, 1200);
  const end = Math.min(lastClose + 240, 1380);
  if (end <= start) {
    return { openTime: "18:00", closeTime: "22:00", nextDay: false };
  }
  return {
    openTime: minutesToTimeString(start),
    closeTime: minutesToTimeString(end),
    nextDay: false,
  };
}

function makePreset(days: readonly number[]): HoursDraftInterval[] {
  return days.map((day) => ({
    id: createDraftId(),
    day_of_week: day,
    openTime: "07:00",
    closeTime: "17:00",
    nextDay: false,
  }));
}

export function HoursEditor({
  value,
  onChange,
  specialHoursNote,
  onSpecialHoursNoteChange,
  serverError,
}: HoursEditorProps) {
  const { errors } = draftToIntervals(value);

  const byDay = new Map<number, HoursDraftInterval[]>();
  for (const row of value) {
    const list = byDay.get(row.day_of_week) ?? [];
    list.push(row);
    byDay.set(row.day_of_week, list);
  }

  function updateRow(id: string, patch: Partial<HoursDraftInterval>) {
    onChange(value.map((row) => (row.id === id ? { ...row, ...patch } : row)));
  }

  function removeRow(id: string) {
    onChange(value.filter((row) => row.id !== id));
  }

  function addShift(day: number) {
    const dayRows = byDay.get(day) ?? [];
    const suggested = suggestNextShift(dayRows);
    onChange([
      ...value,
      {
        id: createDraftId(),
        day_of_week: day,
        ...suggested,
      },
    ]);
  }

  function setDay24Hours(day: number) {
    const withoutDay = value.filter((row) => row.day_of_week !== day);
    onChange([
      ...withoutDay,
      {
        id: createDraftId(),
        day_of_week: day,
        openTime: "00:00",
        closeTime: "00:00",
        nextDay: true,
      },
    ]);
  }

  function copyDayToAll(day: number) {
    const template = byDay.get(day) ?? [];
    const next: HoursDraftInterval[] = [];
    for (const targetDay of WEEKDAY_ORDER) {
      for (const row of template) {
        next.push({
          id: createDraftId(),
          day_of_week: targetDay,
          openTime: row.openTime,
          closeTime: row.closeTime,
          nextDay: row.nextDay,
        });
      }
    }
    onChange(next);
  }

  return (
    <div className="hours-editor">
      <div className="hours-editor__presets" role="group" aria-label="Hours presets">
        <Button
          type="button"
          variant="secondary"
          onClick={() => onChange(makePreset([1, 2, 3, 4, 5]))}
        >
          Mon–Fri 7 AM–5 PM
        </Button>
        <Button
          type="button"
          variant="secondary"
          onClick={() => onChange(makePreset([0, 1, 2, 3, 4, 5, 6]))}
        >
          Daily 7 AM–5 PM
        </Button>
        {value.length > 0 ? (
          <Button type="button" variant="ghost" onClick={() => onChange([])}>
            Clear all
          </Button>
        ) : null}
      </div>

      {serverError ? <Notice tone="error">{serverError}</Notice> : null}

      <div className="hours-editor__days">
        {WEEKDAY_ORDER.map((day) => {
          const dayLabel = DAY_NAMES[day]!;
          const dayRows = byDay.get(day) ?? [];
          const dayError = errors.dayErrors[day];

          return (
            <div key={day} className="hours-day">
              <div className="hours-day__header">
                <span className="hours-day__name">{dayLabel}</span>
                {dayRows.length === 0 ? (
                  <div className="hours-day__closed-row">
                    <span className="shop-form-muted">Closed</span>
                    <div className="hours-day__actions">
                      <Button type="button" variant="ghost" onClick={() => addShift(day)}>
                        + Add hours
                      </Button>
                      <Button type="button" variant="ghost" onClick={() => setDay24Hours(day)}>
                        24 hours
                      </Button>
                    </div>
                  </div>
                ) : null}
              </div>

              {dayRows.length > 0 ? (
                <div className="hours-day__shifts">
                  {dayRows.map((row, idx) => {
                    const shiftNum = idx + 1;
                    const rowError = errors.intervalErrors[row.id];
                    const preview = previewRow(row);
                    return (
                      <div key={row.id} className="hours-shift">
                        <div className="hours-shift__controls">
                          <input
                            type="time"
                            className="ui-field__input hours-shift__time"
                            aria-label={`${dayLabel} shift ${shiftNum} open time`}
                            aria-invalid={Boolean(rowError) || undefined}
                            value={row.openTime}
                            onChange={(e) => updateRow(row.id, { openTime: e.target.value })}
                          />
                          <span className="hours-shift__sep" aria-hidden="true">
                            –
                          </span>
                          <input
                            type="time"
                            className="ui-field__input hours-shift__time"
                            aria-label={`${dayLabel} shift ${shiftNum} close time`}
                            aria-invalid={Boolean(rowError) || undefined}
                            value={row.closeTime}
                            onChange={(e) => updateRow(row.id, { closeTime: e.target.value })}
                          />
                          <button
                            type="button"
                            className={`form-chip${row.nextDay ? " form-chip--active" : ""}`}
                            aria-pressed={row.nextDay}
                            aria-label={`${dayLabel} shift ${shiftNum} closes next day`}
                            onClick={() => updateRow(row.id, { nextDay: !row.nextDay })}
                          >
                            Next day
                          </button>
                          <Button
                            type="button"
                            variant="ghost"
                            aria-label={`Remove ${dayLabel} shift ${shiftNum}`}
                            onClick={() => removeRow(row.id)}
                          >
                            Remove
                          </Button>
                        </div>
                        {preview ? (
                          <span className="hours-shift__preview">{preview}</span>
                        ) : null}
                        {rowError ? (
                          <p className="ui-field__error" role="alert">
                            {rowError}
                          </p>
                        ) : null}
                      </div>
                    );
                  })}

                  <div className="hours-day__actions">
                    <Button type="button" variant="ghost" onClick={() => addShift(day)}>
                      + Add shift
                    </Button>
                    <Button type="button" variant="ghost" onClick={() => setDay24Hours(day)}>
                      24 hours
                    </Button>
                    <Button type="button" variant="ghost" onClick={() => copyDayToAll(day)}>
                      Copy to all days
                    </Button>
                  </div>

                  {dayError ? (
                    <p className="ui-field__error" role="alert">
                      {dayError}
                    </p>
                  ) : null}
                </div>
              ) : null}
            </div>
          );
        })}
      </div>

      <TextField
        label="Special hours note (optional)"
        placeholder="e.g. Closed Thanksgiving; patio closes at dusk"
        value={specialHoursNote}
        onChange={(e) => onSpecialHoursNoteChange(e.target.value)}
      />
    </div>
  );
}
