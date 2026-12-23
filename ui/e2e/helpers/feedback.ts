import { expect, type Locator, type Page } from '@playwright/test';

/**
 * Count what the page shows changing: any DOM change but the tooltip that
 * hovering or focusing the control brings up.
 */
async function watchChanges(page: Page): Promise<() => Promise<number>> {
  await page.evaluate(() => {
    const seen = window as unknown as { sweep?: { count: number; observer: MutationObserver } };
    seen.sweep?.observer.disconnect();
    const inTooltip = (node: Node) =>
      Boolean((node instanceof Element ? node : node.parentElement)?.closest('[role="tooltip"]'));
    const state = {
      count: 0,
      observer: new MutationObserver((records) => {
        state.count += records.filter(
          (record) =>
            !inTooltip(record.target) &&
            ![...record.addedNodes, ...record.removedNodes].some(inTooltip),
        ).length;
      }),
    };
    state.observer.observe(document.body, {
      subtree: true,
      childList: true,
      characterData: true,
      attributes: true,
      attributeFilter: [
        'aria-busy',
        'aria-checked',
        'aria-expanded',
        'aria-pressed',
        'aria-selected',
        'aria-sort',
        'class',
        'disabled',
        'hidden',
        'open',
      ],
    });
    seen.sweep = state;
  });
  return () =>
    page.evaluate(
      // A full page load took the counter with it, and is itself feedback.
      () => (window as unknown as { sweep?: { count: number } }).sweep?.count ?? 1,
    );
}

/** The selected tab or filter: pressing it again rightly changes nothing. */
async function isCurrent(control: Locator): Promise<boolean> {
  return control.evaluate((element) => {
    const input = element instanceof HTMLLabelElement ? element.control : element;
    return (
      element.getAttribute('aria-selected') === 'true' ||
      element.getAttribute('aria-pressed') === 'true' ||
      element.getAttribute('aria-current') !== null ||
      (input instanceof HTMLInputElement && input.type === 'radio' && input.checked)
    );
  });
}

/** Whether a checkbox or radio is ticked, which it shows without a DOM change. */
async function ticked(control: Locator): Promise<boolean | null> {
  return control.evaluate((element) => {
    const input = element instanceof HTMLLabelElement ? element.control : element;
    return input instanceof HTMLInputElement ? input.checked : null;
  });
}

/**
 * Presses that show nothing. `around` wraps one press of a control: any change
 * to the page, a download, a file picker or a navigation counts as feedback.
 * Each press gets a client address of its own, so the rate limits are not
 * what is being tested. `uncover` closes what a late drawer put over the
 * control, before the control is hovered again.
 */
export function recordFeedback(
  page: Page,
  nextClientAddress: () => string,
  uncover: () => Promise<void> = async () => {},
) {
  const silent: string[] = [];
  let handedOver = 0;
  page.on('download', () => {
    handedOver++;
  });
  page.on('filechooser', () => {
    handedOver++;
  });
  const around = async (control: Locator, kind: string, press: () => Promise<boolean>) => {
    const current = await isCurrent(control);
    await page.setExtraHTTPHeaders({ 'X-Forwarded-For': nextClientAddress() });
    await control.hover({ timeout: 10_000 }).catch(async () => {
      await uncover();
      await control.hover({ timeout: 10_000 });
    });
    const changes = await watchChanges(page);
    const was = await ticked(control);
    const before = handedOver;
    const from = page.url();
    const pressed = await press();
    if (!pressed || current) return;
    if (was !== null && (await ticked(control)) !== was) return;
    await expect
      .poll(async () => (await changes()) > 0 || handedOver > before || page.url() !== from, {
        timeout: 3000,
      })
      .toBe(true)
      .catch(() => silent.push(kind));
  };
  return { around, silent };
}
