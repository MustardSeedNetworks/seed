import type { ReactNode } from 'react';

/**
 * Story parameters and globals that size the browser to a published width.
 * Tailwind breakpoints and container queries only answer to the real viewport,
 * so a width set on a wrapper div would measure a layout the user never sees.
 */
export function atViewport(width: number, height = 900) {
  const key = `w${width}`;
  return {
    parameters: {
      layout: 'fullscreen',
      viewport: {
        options: {
          [key]: { name: `${width}px`, styles: { width: `${width}px`, height: `${height}px` } },
        },
      },
    },
    globals: { viewport: { value: key, isRotated: false } },
  };
}

/**
 * The content column the app shell leaves a page: the rail is `w-56` from the
 * `lg` breakpoint up, so a card is as wide here as it is on the real page.
 */
export function ShellFrame({ children }: { children: ReactNode }) {
  return <div className="lg:pl-56">{children}</div>;
}

/**
 * Every element under `root` whose box reaches past `root`'s own box, plus
 * `root` itself if it scrolls. A truncated span is fine: its box stays inside
 * and only its text is clipped.
 */
export function reachesPast(root: HTMLElement, tolerancePx = 1): string[] {
  const edge = root.getBoundingClientRect();
  const out: string[] = [];
  if (root.scrollWidth > root.clientWidth) {
    out.push(`container scrolls by ${root.scrollWidth - root.clientWidth}px`);
  }
  for (const el of Array.from(root.querySelectorAll<HTMLElement>('*'))) {
    const r = el.getBoundingClientRect();
    if (r.width === 0 || r.height === 0) {
      continue;
    }
    const past = Math.max(r.right - edge.right, edge.left - r.left);
    if (past > tolerancePx) {
      out.push(`${el.tagName.toLowerCase()} "${el.textContent?.trim().slice(0, 60)}" +${past}px`);
    }
  }
  return out;
}

/** How far the document is wider than the viewport; positive means it scrolls sideways. */
export function documentOverflow(): number {
  return document.documentElement.scrollWidth - document.documentElement.clientWidth;
}

/** True when the two boxes share a horizontal band, i.e. sit on one line. */
export function onSameLine(a: DOMRect, b: DOMRect): boolean {
  return b.top < a.bottom && a.top < b.bottom;
}
