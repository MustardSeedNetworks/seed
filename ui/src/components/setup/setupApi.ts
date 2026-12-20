/**
 * The daemon's half of first-run setup that runs before a session exists:
 * reading the setup status and claiming the install. Both are pre-session
 * endpoints, so they go straight to fetch with no CSRF token.
 */

import { responseToApiError } from '@mustardseednetworks/auth-ui/errors';
import {
  isSetupStatus,
  type SetupCompleteRequest,
  type SetupStatus,
} from '@mustardseednetworks/auth-ui/firstrun';
import type { SetupClaimOutcome } from '@mustardseednetworks/auth-ui/setup';
import type { LoginOutcome } from '../../hooks/useAuth';
import { LogComponents, logger } from '../../lib/logger';

const API_BASE: string = import.meta.env.VITE_API_BASE || '';

/**
 * GET /api/v1/setup/status. A refusal, the 503 of an install that could not
 * write its setup code included, rejects with the daemon's message and next
 * step for the wizard to show beside Retry.
 */
export async function fetchSetupStatus(signal?: AbortSignal): Promise<SetupStatus> {
  const response = await fetch(`${API_BASE}/api/v1/setup/status`, signal ? { signal } : {});
  if (!response.ok) {
    throw await responseToApiError(response);
  }
  const body: unknown = await response.json();
  if (!isSetupStatus(body)) {
    throw new Error('The setup status answer is not a setup status.');
  }
  return body;
}

/**
 * POST /api/v1/setup/complete, then sign in with the new account: the claim
 * creates the admin but opens no session. A failed sign-in after a good claim
 * leaves the account in place, so the wizard ends and the sign-in form takes
 * over. Never retried: the code is single use.
 */
export async function claimSetup(
  request: SetupCompleteRequest,
  signal: AbortSignal,
  login: (username: string, password: string) => Promise<LoginOutcome>,
): Promise<SetupClaimOutcome> {
  const response = await fetch(`${API_BASE}/api/v1/setup/complete`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(request),
    signal,
  });
  if (!response.ok) {
    throw await responseToApiError(response);
  }
  logger.info(LogComponents.SETUP, 'Setup complete request succeeded', {
    username: request.username,
    updates: request.updates,
  });
  const outcome = await login(request.username, request.password);
  if (outcome.status !== 'ok') {
    logger.error(LogComponents.SETUP, 'Sign-in after setup failed', null, {
      username: request.username,
    });
    return 'claimed';
  }
  return 'signed-in';
}
