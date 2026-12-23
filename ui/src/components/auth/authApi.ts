/**
 * Seed's sign-in, recovery and account endpoints, for the auth-ui adapters.
 * Everything goes through the API client, which refreshes a lapsed access token
 * once and carries the CSRF header, and rejects with the daemon's ApiError. A
 * factor change trades the password for a step-up first; nothing here retries a
 * refusal, since a retried password or code counts toward the lockout.
 */

import {
  isPasskeyRecoveryGrant,
  type PasskeyRecoveryGrant,
} from '@mustardseednetworks/auth-ui/firstrun';
import { api, STEP_UP_HEADER } from '../../api';
import { requestStepUp } from '../../api/stepUp';
import type { LoginResponse } from '../../types/generated/login-response';
import type { MFAStatusResponse } from '../../types/generated/mfa-status-response';
import type { PasskeyEntry } from '../../types/generated/passkey-entry';
import type { PasswordChangeResponse } from '../../types/generated/password-change-response';
import type {
  SSOProviderEntry,
  SSOProvidersResponse,
} from '../../types/generated/sso-providers-response';
import type { TokenListItem } from '../../types/generated/token-list-item';
import type { TOTPSetupResponse } from '../../types/generated/totp-setup-response';
import type { WebAuthnCreationOptionsResponse } from '../../types/generated/webauthn-creation-options-response';
import type { WebAuthnRequestOptionsResponse } from '../../types/generated/webauthn-request-options-response';

/**
 * How long a sign-in may hang before it is abandoned: long enough for a slow
 * but working server, short enough that an unresponsive one gives an error
 * rather than a form that never re-enables.
 */
export const SIGN_IN_TIMEOUT_MS = 15_000;

/** The daemon accepted the connection and did not answer in time. */
export class NoAnswerError extends Error {}

async function withDeadline<T>(
  signal: AbortSignal,
  request: (signal: AbortSignal) => Promise<T>,
): Promise<T> {
  const deadline = AbortSignal.timeout(SIGN_IN_TIMEOUT_MS);
  try {
    return await request(AbortSignal.any([signal, deadline]));
  } catch (err) {
    // The signal is asked, not the error: Chromium raises TimeoutError here and
    // WebKit AbortError.
    throw deadline.aborted && !signal.aborted ? new NoAnswerError() : err;
  }
}

// --- Sign-in -----------------------------------------------------------------

export function loginWithPassword(
  username: string,
  password: string,
  signal: AbortSignal,
): Promise<LoginResponse> {
  return withDeadline(signal, (bounded) =>
    api.post<LoginResponse>('/api/v1/auth/login', { username, password }, { signal: bounded }),
  );
}

export async function loginWithTotp(
  mfaToken: string,
  code: string,
  signal: AbortSignal,
): Promise<void> {
  await withDeadline(signal, (bounded) =>
    api.post<LoginResponse>('/api/v1/auth/login/totp', { mfaToken, code }, { signal: bounded }),
  );
}

export async function passkeyLoginBegin(
  signal: AbortSignal,
): Promise<PublicKeyCredentialRequestOptionsJSON> {
  const options = await api.post<WebAuthnRequestOptionsResponse>(
    '/api/v1/auth/webauthn/login/begin',
    {},
    { signal },
  );
  return options.publicKey;
}

export async function passkeyLoginFinish(
  credential: AuthenticationResponseJSON,
  signal: AbortSignal,
): Promise<void> {
  await api.post<LoginResponse>('/api/v1/auth/webauthn/login/finish', credential, { signal });
}

/** The single sign-on providers the server offers; none below Pro. */
export async function ssoProviders(signal: AbortSignal): Promise<SSOProviderEntry[]> {
  const body = await api.get<SSOProvidersResponse>('/api/v1/sso/providers', { signal });
  return body.providers ?? [];
}

// --- Recovery ----------------------------------------------------------------

export function recoveryStatus(signal: AbortSignal): Promise<unknown> {
  return api.get<unknown>('/api/v1/recovery/status', { signal });
}

export async function recoveryComplete(
  token: string,
  password: string,
  signal: AbortSignal,
): Promise<void> {
  await api.post<unknown>('/api/v1/recovery/complete', { token, password }, { signal });
}

export async function passkeyRecoveryBegin(
  signal: AbortSignal,
): Promise<PublicKeyCredentialRequestOptionsJSON> {
  const options = await api.post<WebAuthnRequestOptionsResponse>(
    '/api/v1/recovery/passkey/begin',
    {},
    { signal },
  );
  return options.publicKey;
}

export async function passkeyRecoveryFinish(
  credential: AuthenticationResponseJSON,
  signal: AbortSignal,
): Promise<PasskeyRecoveryGrant> {
  const body = await api.post<unknown>('/api/v1/recovery/passkey/finish', credential, { signal });
  if (!isPasskeyRecoveryGrant(body)) {
    throw new Error('The passkey recovery answer is not a grant.');
  }
  return body;
}

export async function passkeyRecoveryComplete(
  grant: string,
  password: string,
  signal: AbortSignal,
): Promise<void> {
  await api.post<unknown>('/api/v1/recovery/passkey/complete', { grant, password }, { signal });
}

// --- Account -----------------------------------------------------------------

/** Trades the password for the header of one guarded request. */
async function guarded(password: string, signal: AbortSignal): Promise<RequestInit> {
  const grant = await requestStepUp(password);
  return { signal, headers: { [STEP_UP_HEADER]: grant.token } };
}

/**
 * Resolves whether this browser is still signed in: the daemon ends every
 * session of the account and opens a new one here, unless it could not.
 */
export async function changePassword(
  currentPassword: string,
  newPassword: string,
  revokeApiTokens: boolean,
  signal: AbortSignal,
): Promise<boolean> {
  const body = await api.post<PasswordChangeResponse>(
    '/api/v1/auth/password',
    { currentPassword, newPassword, revokeApiTokens },
    { signal },
  );
  return body.signedIn;
}

/** How many API tokens the signed-in user has in force; the list keeps the revoked ones. */
export async function apiTokenCount(signal: AbortSignal): Promise<number> {
  const tokens = await api.get<TokenListItem[]>('/api/v1/tokens', { signal });
  return tokens.filter((token) => !token.revokedAt).length;
}

/** Whether an authenticator app works. One that needs setting up again is offered setup. */
export async function totpEnabled(signal: AbortSignal): Promise<boolean> {
  const status = await api.get<MFAStatusResponse>('/api/v1/auth/mfa/status', { signal });
  return status.totpEnabled && status.totpNeedsSetup !== true;
}

export async function totpBegin(password: string, signal: AbortSignal): Promise<TOTPSetupResponse> {
  return api.post<TOTPSetupResponse>(
    '/api/v1/auth/totp/setup',
    {},
    await guarded(password, signal),
  );
}

export async function totpConfirm(code: string, signal: AbortSignal): Promise<void> {
  await api.post<unknown>('/api/v1/auth/totp/verify', { code }, { signal });
}

export async function totpRemove(
  password: string,
  code: string,
  signal: AbortSignal,
): Promise<void> {
  await api.post<unknown>('/api/v1/auth/totp/disable', { code }, await guarded(password, signal));
}

export function passkeyList(signal: AbortSignal): Promise<PasskeyEntry[]> {
  return api.get<PasskeyEntry[]>('/api/v1/auth/webauthn/credentials', { signal });
}

export async function passkeyRegisterBegin(
  password: string,
  signal: AbortSignal,
): Promise<PublicKeyCredentialCreationOptionsJSON> {
  const options = await api.post<WebAuthnCreationOptionsResponse>(
    '/api/v1/auth/webauthn/register/begin',
    {},
    await guarded(password, signal),
  );
  return options.publicKey;
}

/** The username is not sent: register/finish reads it from the session. */
export async function passkeyRegisterFinish(
  credential: RegistrationResponseJSON,
  name: string,
  signal: AbortSignal,
): Promise<void> {
  await api.post<unknown>(
    '/api/v1/auth/webauthn/register/finish',
    { name, credential },
    { signal },
  );
}

export async function passkeyRename(id: string, name: string, signal: AbortSignal): Promise<void> {
  await api.post<void>(
    `/api/v1/auth/webauthn/credentials/${encodeURIComponent(id)}/rename`,
    { name },
    { signal },
  );
}

export async function passkeyRemove(
  id: string,
  password: string,
  signal: AbortSignal,
): Promise<void> {
  await api.delete<void>(
    `/api/v1/auth/webauthn/credentials/${encodeURIComponent(id)}`,
    await guarded(password, signal),
  );
}
