/**
 * SeedLogo — Seed's one product mark: a hub with eight spokes.
 *
 * - Default (plain): a bare glyph; pass `className` for size and colour.
 * - `badge`: the glyph on the brand chip (the rail and the phone top bar).
 *
 * `public/favicon.svg` draws the same mark; change the two together.
 */

import type { JSX } from 'react';
import { cn } from '../../styles/theme';

interface SeedLogoProps {
  /** Plain glyph: classes applied directly to the `<svg>` (size + color). */
  className?: string;
  /** Render on the brand chip (the rail mark). */
  badge?: boolean;
  /** Chip classes (size + shadow). Only used when `badge`. */
  badgeClassName?: string;
  /** Glyph classes inside the chip (size). Only used when `badge`. */
  glyphClassName?: string;
}

function HubGlyph({
  className,
  testId,
}: {
  className: string | undefined;
  testId?: string;
}): JSX.Element {
  return (
    <svg
      viewBox="0 0 48 48"
      fill="none"
      aria-hidden="true"
      data-testid={testId}
      className={className}
    >
      <circle cx="24" cy="24" r="20" stroke="currentColor" strokeWidth="2" opacity="0.3" />
      <circle cx="24" cy="24" r="14" stroke="currentColor" strokeWidth="2" opacity="0.5" />
      <circle cx="24" cy="24" r="4" fill="currentColor" />
      <line
        x1="24"
        y1="10"
        x2="24"
        y2="18"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
      />
      <line
        x1="24"
        y1="30"
        x2="24"
        y2="38"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
      />
      <line
        x1="10"
        y1="24"
        x2="18"
        y2="24"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
      />
      <line
        x1="30"
        y1="24"
        x2="38"
        y2="24"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
      />
      <line
        x1="14.1"
        y1="14.1"
        x2="19.1"
        y2="19.1"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
      />
      <line
        x1="28.9"
        y1="28.9"
        x2="33.9"
        y2="33.9"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
      />
      <line
        x1="33.9"
        y1="14.1"
        x2="28.9"
        y2="19.1"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
      />
      <line
        x1="14.1"
        y1="33.9"
        x2="19.1"
        y2="28.9"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
      />
      <circle cx="24" cy="8" r="3" fill="currentColor" />
      <circle cx="24" cy="40" r="3" fill="currentColor" />
      <circle cx="8" cy="24" r="3" fill="currentColor" />
      <circle cx="40" cy="24" r="3" fill="currentColor" />
      <circle cx="12.3" cy="12.3" r="2.5" fill="currentColor" />
      <circle cx="35.7" cy="35.7" r="2.5" fill="currentColor" />
      <circle cx="35.7" cy="12.3" r="2.5" fill="currentColor" />
      <circle cx="12.3" cy="35.7" r="2.5" fill="currentColor" />
    </svg>
  );
}

export function SeedLogo({
  className,
  badge = false,
  badgeClassName,
  glyphClassName,
}: SeedLogoProps): JSX.Element {
  if (badge) {
    return (
      <div
        data-testid="product-mark"
        // Family chip shape: flat brand-primary at 11px, matching the ST and
        // NI monogram chips. Seed keeps its glyph rather than a monogram.
        className={cn('rounded-[11px] bg-brand-primary flex-center', badgeClassName)}
      >
        <HubGlyph className={cn('text-on-brand', glyphClassName)} />
      </div>
    );
  }
  return <HubGlyph className={className} testId="product-mark" />;
}
