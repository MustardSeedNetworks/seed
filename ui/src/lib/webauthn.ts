/**
 * webauthn — the daemon half of the passkey ceremonies.
 *
 * auth-ui runs the browser ceremony: it hands the daemon's base64url options
 * JSON to the native `PublicKeyCredential.parse*OptionsFromJSON` and returns the
 * credential's own `toJSON()`, which is the shape go-webauthn parses. What stays
 * here is Seed's half: the endpoints and the wording of a refused ceremony.
 *
 * A prompt the operator dismisses surfaces as `NotAllowedError`, and auth-ui
 * raises the same when no credential comes back; both read as a cancel.
 */

import {
  createPasskeyCredential,
  getPasskeyCredential,
  supportsPasskeys,
} from '@mustardseednetworks/auth-ui/webauthn';

import { api } from '../api';
import type { LoginResponse } from '../types/generated/login-response';
import type { WebAuthnCreationOptionsResponse } from '../types/generated/webauthn-creation-options-response';
import type { WebAuthnRequestOptionsResponse } from '../types/generated/webauthn-request-options-response';

async function ceremony<T>(
  unsupported: string,
  cancelled: string,
  run: () => Promise<T>,
): Promise<T> {
  if (!supportsPasskeys()) {
    throw new Error(unsupported);
  }
  try {
    return await run();
  } catch (err) {
    if (err instanceof DOMException && err.name === 'NotAllowedError') {
      throw new Error(cancelled, { cause: err });
    }
    throw err;
  }
}

/**
 * Asks the daemon to begin enrolling a passkey for the signed-in user. The
 * route takes a step-up: pass its header, or leave it out and the api client
 * asks for the password itself (StepUpDialog).
 */
export async function beginPasskeyRegistration(
  signal?: AbortSignal,
  headers?: Record<string, string>,
): Promise<PublicKeyCredentialCreationOptionsJSON> {
  const options = await api.post<WebAuthnCreationOptionsResponse>(
    '/api/v1/auth/webauthn/register/begin',
    {},
    { ...(signal ? { signal } : {}), ...(headers ? { headers } : {}) },
  );
  return options.publicKey;
}

/**
 * Enrols the credential the browser created under the name the user gave it.
 * The username is not sent: register/finish reads it from the session.
 */
export async function finishPasskeyRegistration(
  credential: RegistrationResponseJSON,
  name: string,
  signal?: AbortSignal,
): Promise<void> {
  await api.post(
    '/api/v1/auth/webauthn/register/finish',
    { name, credential },
    signal ? { signal } : undefined,
  );
}

/** registerPasskey runs the creation ceremony and enrols the result as name. */
export async function registerPasskey(name: string): Promise<void> {
  await ceremony(
    'This browser cannot create a passkey.',
    'Passkey creation was cancelled.',
    async () => {
      const credential = await createPasskeyCredential(await beginPasskeyRegistration());
      await finishPasskeyRegistration(credential, name);
    },
  );
}

/**
 * loginWithPasskey runs the assertion ceremony and returns the session it wins.
 *
 * Sign-in is username-free: the browser offers whichever passkey it holds for
 * this server, and the passkey names the account. The ceremony itself travels
 * in an HttpOnly cookie that begin sets and finish consumes.
 */
export async function loginWithPasskey(): Promise<LoginResponse> {
  return ceremony(
    'This browser cannot use a passkey.',
    'Passkey sign-in was cancelled.',
    async () => {
      const options = await api.post<WebAuthnRequestOptionsResponse>(
        '/api/v1/auth/webauthn/login/begin',
        {},
      );
      const credential = await getPasskeyCredential(options.publicKey);
      return api.post<LoginResponse>('/api/v1/auth/webauthn/login/finish', credential);
    },
  );
}
