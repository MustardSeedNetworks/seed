import { notifyManager } from '@tanstack/react-query';
import { act, type RenderResult, render } from '@testing-library/react';
import type { ReactElement } from 'react';
import { vi } from 'vitest';

// React Query hands results over on a zero timer, which act() does not wait for.
notifyManager.setScheduler(queueMicrotask);

/**
 * Renders, and returns once every read and on-demand import the render started
 * has been answered and drawn: it goes round until a round draws nothing new.
 * Mocked reads answer at once, so there is nothing to poll for: a test
 * that polls with findBy has one second of real time for it, which a busy
 * machine can spend before React gets a turn.
 */
export async function renderSettled(ui: ReactElement): Promise<RenderResult> {
  let result: RenderResult | undefined;
  await act(async () => {
    result = render(ui);
  });
  if (!result) throw new Error('render did not run');
  let drawn: string;
  do {
    drawn = document.body.innerHTML;
    await act(() => vi.dynamicImportSettled());
  } while (drawn !== document.body.innerHTML);
  return result;
}
