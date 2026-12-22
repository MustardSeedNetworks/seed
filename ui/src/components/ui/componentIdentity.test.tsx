/**
 * Render work skipped by the React Compiler rather than by memo()
 * (UI-SEED-41 slice 6, #3066).
 *
 * A compiled component re-rendered with unchanged props returns the
 * elements it cached, so its children are not called again. This
 * fails when the compiler is removed from the vitest config, and when @babel/core is 8: compiler 1.0.0 cannot
 * lower a defaulted destructured prop (`variant = 'floating'`) there and
 * skips the whole component.
 */

import { render } from '@testing-library/react';
import type { ReactNode } from 'react';
import { describe, expect, it, vi } from 'vitest';

import { Fab } from './Fab';

const { tooltipRenders } = vi.hoisted(() => ({ tooltipRenders: vi.fn() }));
vi.mock('@mustardseednetworks/ui-shared/Tooltip', () => ({
  Tooltip: ({ children }: { children: ReactNode }): ReactNode => {
    tooltipRenders();
    return children;
  },
}));

describe('compiled components skip work on an unchanged re-render', () => {
  it('Fab does not re-render its tooltip', () => {
    tooltipRenders.mockClear();
    const { rerender } = render(<Fab />);
    const first = tooltipRenders.mock.calls.length;
    rerender(<Fab />);
    expect(first).toBeGreaterThan(0);
    expect(tooltipRenders).toHaveBeenCalledTimes(first);
  });
});
