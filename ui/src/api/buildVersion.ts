/**
 * Unauthenticated daemon probes. /__version needs no session and no CSRF
 * token, and must not run the client's 401 refresh/retry (a poller that
 * refreshes a session is not asking whether the daemon is up), so it goes
 * straight to fetch from here, where the raw-fetch gate allows it.
 */

const API_BASE: string = import.meta.env.VITE_API_BASE || '';

const VERSION_PATH = '/__version';

/**
 * Resolves when the daemon answers /__version with a 2xx; rejects otherwise.
 * Only the status matters, so the body is cancelled: /__version is
 * Cache-Control: no-store, and the browser holds an unread no-store body open
 * as an in-flight request, which keeps the page from ever going network-idle.
 */
export async function pingDaemon(signal: AbortSignal): Promise<void> {
  const response = await fetch(`${API_BASE}${VERSION_PATH}`, { signal });
  await response.body?.cancel();
  if (!response.ok) {
    throw new Error(`status ${response.status}`);
  }
}

/**
 * One no-store GET of /__version. The response is handed back whole: the rail
 * reads the build from it, and a restart waits on it (auth-ui reads its
 * startedAt).
 */
export function probeVersion(signal: AbortSignal): Promise<Response> {
  return fetch(`${API_BASE}${VERSION_PATH}`, { cache: 'no-store', signal });
}
