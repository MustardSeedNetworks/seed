/**
 * Setup API utilities
 *
 * Provides API functions for the initial setup process.
 */

import { type ApiError, responseToApiError } from '@mustardseednetworks/auth-ui/errors';
import { isSetupStatus, type SetupStatus } from '@mustardseednetworks/auth-ui/firstrun';
import { describeThrown, LogComponents, logger } from '../../lib/logger';

// API base URL for setup endpoints
const API_BASE: string = import.meta.env.VITE_API_BASE || '';

/**
 * What the setup check learned: the status, or why setup is pending but cannot
 * be offered (503: the daemon could not write the setup code, and its answer
 * names the log and the headless `seed setup --generate-password`).
 */
export type SetupCheck = { status: SetupStatus } | { unavailable: ApiError };

/**
 * Checks if initial setup is required by querying the API status endpoint.
 * Backend mounts this at /api/v1/setup/status (the unversioned /api/setup/...
 * path returns 401 from the auth catch-all middleware and the wizard never
 * fires — root cause of the "wizard doesn't appear" symptom on v0.191.x).
 */
export async function checkSetupStatus(): Promise<SetupCheck> {
  try {
    const response = await fetch(`${API_BASE}/api/v1/setup/status`);
    if (response.status === 503) {
      return { unavailable: await responseToApiError(response) };
    }
    if (response.ok) {
      const body: unknown = await response.json();
      if (isSetupStatus(body)) {
        return { status: body };
      }
      logger.warn(LogComponents.SETUP, 'Setup status response is malformed');
    }
  } catch (err) {
    // If we can't reach the API, assume setup is complete
    logger.warn(LogComponents.SETUP, 'Setup status unreachable', { error: describeThrown(err) });
  }
  return { status: { needsSetup: false } };
}
