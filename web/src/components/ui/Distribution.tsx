import "./Distribution.css";

export interface DistributionProps {
  label: string;
  /** The answer most people gave, in words. */
  headline: string;
  /** Every answer with its count, so the bar never has to be read on its own. */
  breakdown?: string;
  /** Counts from the lowest answer to the highest. */
  counts: readonly number[];
}

/** One question's answers as a proportional bar, lowest answer on the left. */
export function Distribution({ label, headline, breakdown, counts }: DistributionProps) {
  const total = counts.reduce((sum, count) => sum + count, 0);
  let offset = 0;
  const segments = counts.map((count, step) => {
    const x = offset;
    offset += total > 0 ? (count / total) * 100 : 0;
    // A two-answer scale uses the ends of the ramp.
    const shade = step === counts.length - 1 ? 3 : step + 1;
    return { count, shade, x, width: offset - x };
  });

  return (
    <div className="distribution">
      <div className="distribution__header">
        <span className="distribution__label">{label}</span>
        <strong className="distribution__headline">{headline}</strong>
      </div>
      <svg className="distribution__bar" width="100%" height="8" aria-hidden="true">
        {segments
          .filter((segment) => segment.count > 0)
          .map((segment) => (
            <rect
              key={segment.shade}
              className={`distribution__segment distribution__segment--${segment.shade}`}
              x={`${segment.x}%`}
              width={`${segment.width}%`}
              height="8"
            />
          ))}
      </svg>
      {breakdown ? <span className="detail-muted">{breakdown}</span> : null}
    </div>
  );
}
