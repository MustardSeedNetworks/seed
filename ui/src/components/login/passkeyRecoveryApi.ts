/**
 * The daemon's half of passkey recovery ("Forgot password" for an account
 * with a passkey). All three steps run before a session exists, so they go
 * straight to fetch with no CSRF token; the HttpOnly ceremony and grant
 * cookies bind each step to this browser.
 */

import { responseToApiError } from '@mustardseednetworks/auth-ui/errors';
import {
  isPasskeyRecoveryGrant,
  type PasskeyRecoveryCompleteRequest,
  type PasskeyRecoveryGrant,
} from '@mustardseednetworks/auth-ui/firstrun';
import type { WebAuthnRequestOptionsResponse } from '../../types/generated/webauthn-request-options-response';

const API_BASE: string = import.meta.env.VITE_API_BASE || '';

async function post(path: string, body: unknown, signal: AbortSignal): Promise<Response> {
  const response = await fetch(`${API_BASE}/api/v1/recovery/passkey/${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    credentials: 'same-origin',
    signal,
  });
  if (!response.ok) {
    throw await responseToApiError(response);
  }
  return response;
}

/** POST begin: the options for a discoverable passkey prompt. */
export async function beginPasskeyRecovery(
  signal: AbortSignal,
): Promise<PublicKeyCredentialRequestOptionsJSON> {
  const response = await post('begin', {}, signal);
  const options = (await response.json()) as WebAuthnRequestOptionsResponse;
  return options.publicKey;
}

/** POST finish: the grant the verified passkey earned. */
export async function finishPasskeyRecovery(
  credential: AuthenticationResponseJSON,
  signal: AbortSignal,
): Promise<PasskeyRecoveryGrant> {
  const response = await post('finish', credential, signal);
  const body: unknown = await response.json();
  if (!isPasskeyRecoveryGrant(body)) {
    throw new Error('The passkey recovery answer is not a grant.');
  }
  return body;
}

/** POST complete: spends the grant on the new password. Never retried. */
export async function completePasskeyRecovery(
  request: PasskeyRecoveryCompleteRequest,
  signal: AbortSignal,
): Promise<void> {
  await post('complete', request, signal);
}
