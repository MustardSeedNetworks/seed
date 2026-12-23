/**
 * SeedLogo — Seed's one product mark, on its brand tile. Pass `className` for
 * the size. The image is the file every other icon is generated from
 * (scripts/gen-icons.ts).
 */

import type { JSX } from 'react';
import seedMark from '../../assets/seed-mark.svg';

export function SeedLogo({ className }: { className: string }): JSX.Element {
  return <img src={seedMark} alt="" className={className} data-testid="product-mark" />;
}
