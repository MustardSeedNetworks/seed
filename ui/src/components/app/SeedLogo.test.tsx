import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { SeedLogo } from './SeedLogo';

const ui = (path: string): string => readFileSync(resolve(process.cwd(), path), 'utf8');

describe('SeedLogo', () => {
  it('is decorative: the product name beside it is the text', () => {
    render(<SeedLogo className="h-9 w-9" />);
    const mark = screen.getByTestId('product-mark');
    expect(mark).toHaveAttribute('alt', '');
    expect(mark).toHaveClass('h-9', 'w-9');
  });

  it('is the mark the browser tab shows: run `npm run gen-icons` after editing it', () => {
    expect(ui('public/favicon.svg')).toBe(ui('src/assets/seed-mark.svg'));
  });
});
