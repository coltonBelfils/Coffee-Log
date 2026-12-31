import { useId } from "react";
import "./ui.css";

export interface BinaryRatingControlProps {
  label: string;
  value: boolean | null;
  onChange: (next: boolean | null) => void;
  negativeLabel?: string;
  positiveLabel?: string;
  unratedLabel?: string;
}

/**
 * Explicit three-state binary control per ADR-0003:
 * false (Bad/No) | null (Not yet rated) | true (Good/Yes).
 * Never renders as a checkbox; clicking the active option clears back to null.
 */
export function BinaryRatingControl({
  label,
  value,
  onChange,
  negativeLabel = "No",
  positiveLabel = "Yes",
  unratedLabel = "Not yet rated",
}: BinaryRatingControlProps) {
  const labelId = useId();
  const statusText =
    value === false ? negativeLabel : value === true ? positiveLabel : unratedLabel;

  return (
    <div className="ui-rating" role="group" aria-labelledby={labelId}>
      <div className="ui-rating__header">
        <span id={labelId} className="ui-rating__label">
          {label}
        </span>
        <span className="ui-rating__state">{statusText}</span>
      </div>
      <div className="ui-segmented">
        <button
          type="button"
          className="ui-segmented__option ui-segmented__option--negative"
          aria-pressed={value === false}
          onClick={() => onChange(value === false ? null : false)}
        >
          {negativeLabel}
        </button>
        <button
          type="button"
          className="ui-segmented__option ui-segmented__option--positive"
          aria-pressed={value === true}
          onClick={() => onChange(value === true ? null : true)}
        >
          {positiveLabel}
        </button>
      </div>
    </div>
  );
}
