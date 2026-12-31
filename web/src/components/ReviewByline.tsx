export interface ReviewBylineProps {
  author: string;
  updatedAt: string;
}

/** Who wrote a review and when they last changed it. */
export function ReviewByline({ author, updatedAt }: ReviewBylineProps) {
  return (
    <div className="other-review-card__header">
      <strong className="other-review-card__author">{author}</strong>
      <time className="detail-muted" dateTime={updatedAt}>
        Updated {new Date(updatedAt).toLocaleDateString()}
      </time>
    </div>
  );
}
