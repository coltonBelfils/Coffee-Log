import { useId } from "react";
import "./ui.css";

export type CoarseValue = 1 | 2 | 3;

export interface CoarseRatingControlProps {
  label: string;
  value: CoarseValue | null;
  onChange: (next: CoarseValue | null) => void;
  labels?: readonly [string, string, string];
  unratedLabel?: string;
}

/**
 * Explicit four-state 3-level coarse rating control per ADR-0003:
 * 1 (Bad) | 2 (Medium) | 3 (Good) | null (Not yet rated).
 * Clicking the active option clears back to null.
 */
export function CoarseRatingControl({
  label,
  value,
  onChange,
  labels = ["Bad", "Medium", "Good"],
  unratedLabel = "Not yet rated",
}: CoarseRatingControlProps) {
  const labelId = useId();
  const statusText = value === null ? unratedLabel : labels[value - 1];

  const options: Array<{ score: CoarseValue; text: string; tone: string }> = [
    { score: 1, text: labels[0], tone: "ui-segmented__option--negative" },
    { score: 2, text: labels[1], tone: "ui-segmented__option--medium" },
    { score: 3, text: labels[2], tone: "ui-segmented__option--positive" },
  ];

  return (
    <div className="ui-rating" role="group" aria-labelledby={labelId}>
      <div className="ui-rating__header">
        <span id={labelId} className="ui-rating__label">
          {label}
        </span>
        <span className="ui-rating__state">{statusText}</span>
      </div>
      <div className="ui-segmented">
        {options.map((opt) => (
          <button
            key={opt.score}
            type="button"
            className={`ui-segmented__option ${opt.tone}`}
            aria-pressed={value === opt.score}
            onClick={() => onChange(value === opt.score ? null : opt.score)}
          >
            {opt.text}
          </button>
        ))}
      </div>
    </div>
  );
}
