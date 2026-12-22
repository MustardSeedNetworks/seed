/**
 * Claiming a fresh install. It runs before a session exists, so it goes
 * straight to fetch with no CSRF token.
 */

import { responseToApiError } from '@mustardseednetworks/auth-ui/errors';
import type { SetupCompleteRequest } from '@mustardseednetworks/auth-ui/firstrun';
import type { SetupClaimOutcome } from '@mustardseednetworks/auth-ui/setup';
import { LogComponents, logger } from '../../lib/logger';
import { useAuthStore } from '../../stores/authStore';
import { loginWithPassword } from '../auth/authApi';

const API_BASE: string = import.meta.env.VITE_API_BASE || '';

/**
 * POST /api/v1/setup/complete, then sign in with the new account: the claim
 * creates the admin but opens no session. A failed sign-in after a good claim
 * leaves the account in place, so the wizard ends and the sign-in form takes
 * over. Never retried: the code is single use.
 */
export async function claimSetup(
  request: SetupCompleteRequest,
  signal: AbortSignal,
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
  try {
    await loginWithPassword(request.username, request.password, signal);
  } catch (err) {
    logger.error(LogComponents.SETUP, 'Sign-in after setup failed', err, {
      username: request.username,
    });
    return 'claimed';
  }
  useAuthStore.getState().markSignedIn();
  return 'signed-in';
}
