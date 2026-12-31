export function SkeletonList({ count = 3 }: { count?: number }) {
  return (
    <div className="ui-skeleton-stack" aria-hidden="true">
      {Array.from({ length: count }, (_, idx) => (
        <div key={idx} className="skeleton-card">
          <div className="skeleton-line skeleton-line--title" />
          <div className="skeleton-line skeleton-line--medium" />
          <div className="skeleton-line skeleton-line--short" />
        </div>
      ))}
    </div>
  );
}

export function SkeletonDetail() {
  return (
    <div className="ui-skeleton-stack" aria-hidden="true">
      <div className="skeleton-card">
        <div className="skeleton-line skeleton-line--title" />
        <div className="skeleton-line skeleton-line--short" />
      </div>
      <div className="skeleton-card">
        <div className="skeleton-line skeleton-line--short" />
        <div className="skeleton-line skeleton-line--full" />
        <div className="skeleton-line skeleton-line--medium" />
      </div>
    </div>
  );
}
