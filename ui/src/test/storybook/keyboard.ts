/// <reference types="@vitest/browser-playwright" />
import { expect, waitFor } from 'storybook/test';
import { cdp, page, userEvent } from 'vitest/browser';

/**
 * Real key presses, not synthesized events: a focus trap and native scrolling
 * both react to what the browser does with the key, which user-event's
 * dispatched events do not reproduce.
 */
export async function press(key: string): Promise<void> {
  await userEvent.keyboard(key);
}

/** Resizes the story's viewport and waits until the page reports it. */
export async function setViewport(width: number, height: number): Promise<void> {
  await page.viewport(width, height);
  await waitFor(() => expect(window.innerWidth).toBe(width));
}

/** Runs `check` with the page seeing a touch screen, whose controls are larger. */
export async function onTouchScreen(check: () => Promise<void>): Promise<void> {
  const setTouch = (enabled: boolean) =>
    cdp().send('Emulation.setTouchEmulationEnabled', { enabled });
  await setTouch(true);
  try {
    await waitFor(() => expect(matchMedia('(pointer: coarse)').matches).toBe(true));
    await check();
  } finally {
    await setTouch(false);
  }
}

const TABBABLE =
  'a[href], button, input, select, textarea, summary, [tabindex]:not([tabindex="-1"])';

/**
 * Tab and Shift+Tab once past every tabbable control `root` holds, and fails
 * the first time focus is anywhere but inside it: an open dialog is meant to
 * hold it, and a leak shows at the last control going forward or the first
 * going back.
 */
export async function expectTabStaysWithin(root: HTMLElement): Promise<void> {
  const controls = Array.from(root.querySelectorAll<HTMLElement>(TABBABLE)).filter(
    (control) => !control.hasAttribute('disabled') && control.getClientRects().length > 0,
  );
  const presses = controls.length + 2;
  for (const [name, key] of [
    ['Tab', '{Tab}'],
    ['Shift+Tab', '{Shift>}{Tab}{/Shift}'],
  ] as const) {
    for (let count = 1; count <= presses; count++) {
      await press(key);
      expect(root.contains(document.activeElement), `${name} #${count} left the dialog`).toBe(true);
    }
  }
}
