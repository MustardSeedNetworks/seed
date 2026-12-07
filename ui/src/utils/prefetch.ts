/**
 * Route prefetch — hover-triggered API data warm-up.
 *
 * Called by the shared Sidebar on nav-item hover. Seed-specific route
 * map is intentionally minimal today; populate ROUTE_PREFETCH_MAP with
 * any seed routes whose first paint is bottlenecked by an API round-trip.
 *
 * Safe to call with any path — unknown paths no-op.
 */

import { describeThrown, LogComponents, logger } from '../lib/logger';

type PrefetchFn = () => Promise<unknown>;

const ROUTE_PREFETCH_MAP: Record<string, PrefetchFn[]> = {
  // Populate when seed has slow-to-paint routes worth pre-warming.
};

const prefetched = new Set<string>();

export function prefetchRoute(path: string): void {
  if (prefetched.has(path)) return;

  const fetchers = ROUTE_PREFETCH_MAP[path];
  if (!fetchers) return;

  prefetched.add(path);

  const run = (): void => {
    for (const fn of fetchers) {
      fn().catch((err: unknown) => {
        // A failed prefetch only costs the speed-up; the route loads on navigation.
        logger.warn(LogComponents.UI, 'Route prefetch failed', {
          path,
          error: describeThrown(err),
        });
      });
    }
  };

  if ('requestIdleCallback' in window) {
    window.requestIdleCallback(run, { timeout: 2000 });
  } else {
    setTimeout(run, 100);
  }
}
