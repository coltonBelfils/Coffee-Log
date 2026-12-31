export interface BrandMarkProps {
  className?: string;
}

/**
 * Minimal geometric brand mark (top-down cup rim + subtle crema ring + pour arc).
 * Uses currentColor so it follows tokens.css in light and dark modes.
 */
export function BrandMark({ className }: BrandMarkProps) {
  return (
    <svg
      className={className}
      viewBox="0 0 24 24"
      fill="none"
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="9.25" stroke="currentColor" strokeWidth="1.75" />
      <circle
        cx="12"
        cy="12"
        r="5.5"
        stroke="currentColor"
        strokeWidth="1.4"
        opacity="0.45"
      />
      <path
        d="M12 6.8c-1.8 2 1.8 3.6 0 5.4s1.8 3.2 0 5"
        stroke="currentColor"
        strokeWidth="1.75"
        strokeLinecap="round"
      />
    </svg>
  );
}
