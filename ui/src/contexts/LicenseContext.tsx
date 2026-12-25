/**
 * LicenseContext - Active license tier & feature flags
 *
 * Fetches GET /api/v1/license at app boot, when the window gets focus,
 * hourly, when a mark of the license's end passes and when an action is
 * refused, so a page left open sees its license end; caches the result, and
 * exposes it via `useLicense()`. UI components use this to decide
 * whether to render a feature (`<RequireFeature>`).
 *
 * Server returns FeatureGateResponse-shaped JSON; on a 402 from any
 * gated API call the relevant component can additionally refresh
 * state via `refresh()`.
 *
 * No license is a valid state — the unlicensed (Free) user is the
 * default. Components that read this hook before fetch completes get
 * `null` and should render a loading state or treat the user as Free.
 */

import { createContext, type ReactNode, useContext, useEffect, useRef, useState } from 'react';
import { api, setActionRefusedCallback } from '../api/client';
import i18n from '../i18n';
import type { LicenseStatusResponse } from '../types/generated/license-status-response';

/**
 * Shape of GET /api/v1/license, taken from the generated wire type rather
 * than re-typed here: the hand-written copy carried an optional `features`
 * the Go DTO never sent, so every gate silently read undefined (#2688).
 */
export type LicenseStatus = LicenseStatusResponse;

const REFRESH_MS = 60 * 60 * 1000;

/** Days before the end at which the server's answer changes. */
const MARKS = [30, 7, 0];

/** The longest setTimeout can wait, about 24 days. */
const MAX_WAIT_MS = 2 ** 31 - 1;

/** How long until the next mark has passed; Infinity without one. */
function untilNextMark(expiresAt: string | undefined): number {
  if (!expiresAt) {
    return Number.POSITIVE_INFINITY;
  }
  const end = Date.parse(expiresAt);
  const ahead = MARKS.map((days) => end - days * 24 * REFRESH_MS - Date.now()).filter(
    (wait) => wait > 0,
  );
  // A second later, so that the server is past it too.
  return Math.min(...ahead) + 1000;
}

interface LicenseContextValue {
  /** Latest license fetch, or null while loading / on fetch error. */
  status: LicenseStatus | null;
  /** True while the initial fetch is in flight. */
  loading: boolean;
  /** Last fetch error message, or null if none. */
  error: string | null;
  /** Force a re-fetch (e.g. after activating a key via CLI). */
  refresh: () => Promise<void>;
  /**
   * Convenience: true iff the active license includes the named
   * feature. Treats `status === null` (loading / unlicensed) as false
   * so gated UI hides rather than flashes during boot.
   */
  hasFeature: (feature: string) => boolean;
}

const LicenseContext = createContext<LicenseContextValue | null>(null);

interface LicenseProviderProps {
  children: ReactNode;
  /**
   * Gates the /license fetch to authenticated sessions. Required, not
   * defaulted: an unauthenticated render (the login screen, or any
   * component that mounts before auth settles) must never issue this
   * request. It 401s otherwise, which — via the API client's automatic
   * refresh-then-session-expired handling — fired real logout traffic
   * with no session to log out of and could race a concurrent real
   * login (seed#2422).
   */
  isAuthenticated: boolean;
}

export function LicenseProvider({
  children,
  isAuthenticated,
}: LicenseProviderProps): React.ReactElement {
  const [status, setStatus] = useState<LicenseStatus | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const asked = useRef(0);

  const refresh = async (): Promise<void> => {
    asked.current += 1;
    const turn = asked.current;
    setError(null);
    try {
      const fresh = await api.get<LicenseStatus>('/api/v1/license');
      // An older answer that arrives late does not replace a newer one.
      if (turn !== asked.current) {
        return;
      }
      setStatus(fresh);
    } catch (err) {
      if (turn !== asked.current) {
        return;
      }
      setError(err instanceof Error ? err.message : i18n.t('errors.loadLicense'));
    }
    // Not a `finally`: the React Compiler cannot compile one, and an
    // uncompiled provider hands consumers a new value every render.
    setLoading(false);
  };

  useEffect(() => {
    if (!isAuthenticated) {
      // Logged out (or never logged in): nothing to fetch, and the
      // previous session's license status must not leak into the next.
      asked.current += 1;
      setStatus(null);
      setError(null);
      setLoading(false);
      return;
    }
    setLoading(true);
    const update = (): void => void refresh();
    update();
    window.addEventListener('focus', update);
    setActionRefusedCallback(update);
    const timer = window.setInterval(update, REFRESH_MS);
    return (): void => {
      setActionRefusedCallback(null);
      window.removeEventListener('focus', update);
      window.clearInterval(timer);
    };
  }, [isAuthenticated, refresh]);

  // A mark further away is planned after a later refresh.
  useEffect(() => {
    const wait = untilNextMark(status?.expiresAt);
    if (wait > MAX_WAIT_MS) {
      return;
    }
    const timer = window.setTimeout(() => void refresh(), wait);
    return (): void => window.clearTimeout(timer);
  }, [status, refresh]);

  const hasFeature = (feature: string): boolean => Boolean(status?.features?.includes(feature));

  return (
    <LicenseContext.Provider value={{ status, loading, error, refresh, hasFeature }}>
      {children}
    </LicenseContext.Provider>
  );
}

/**
 * useLicense returns the active license state. Throws if called
 * outside a `<LicenseProvider>` — that always indicates a wiring bug.
 */
export function useLicense(): LicenseContextValue {
  const ctx = useContext(LicenseContext);
  if (!ctx) {
    throw new Error('useLicense() must be called inside <LicenseProvider>');
  }
  return ctx;
}
