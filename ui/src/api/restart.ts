import { SessionUndecidedError } from '@mustardseednetworks/auth-ui/refresh';
import { startedAtFrom, waitForRestart } from '@mustardseednetworks/auth-ui/restart';
import { probeVersion } from './buildVersion';
import { ApiError, api, SessionExpiredError } from './client';

/**
 * Restarting Seed (Settings > General, D-SEED-126). The daemon re-executes
 * itself in place, or runs again inside the Windows service. Sessions live in
 * memory, so the restart ends them: the app reloads once the restarted daemon
 * answers, and that reload lands on sign-in.
 */

/** Reloads the page. A function of its own because a test cannot replace window.location. */
export function reloadPage(): void {
  window.location.reload();
}

/** How long a restart may take before the wait gives up. */
const RESTART_TIMEOUT_MS = 90_000;

interface RestartAccepted {
  startedAt: string;
}

/**
 * Asks Seed to restart (the API client asks for the password step-up) and
 * resolves once the restarted daemon answers /__version.
 */
export async function restartSeed(): Promise<void> {
  // Read before asking: if Seed goes away before its 202 reaches this
  // browser, the restart is recognised by a different startedAt.
  let since = await startedAtFrom(await probeVersion(AbortSignal.timeout(5_000)));
  try {
    since = (await api.post<RestartAccepted>('/api/v1/service/restart', {})).startedAt;
  } catch (err) {
    // A refusal is an answer; anything else is the connection closing under
    // an accepted request, which the wait tells apart from a lost one.
    if (
      err instanceof ApiError ||
      err instanceof SessionExpiredError ||
      err instanceof SessionUndecidedError ||
      since === null
    ) {
      throw err;
    }
  }
  if (since === null) {
    throw new Error('Seed did not report when it started.');
  }
  await waitForRestart({
    since,
    probe: probeVersion,
    signal: AbortSignal.timeout(RESTART_TIMEOUT_MS),
  });
}
