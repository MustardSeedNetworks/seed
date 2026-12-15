import { isStepUpGrant, type StepUpGrant } from '@mustardseednetworks/auth-ui/stepup';
import { ApiError, api } from './client';

/**
 * Re-checks the signed-in user's password for one host action (D-SEED-124).
 * A wrong password is a 403 on the `password` field and counts toward the
 * account lock like a failed sign-in.
 */
export async function requestStepUp(password: string): Promise<StepUpGrant> {
  const grant: unknown = await api.post<unknown>('/api/v1/auth/step-up', { password });
  if (!isStepUpGrant(grant)) {
    throw new Error('The step-up answer carried no token.');
  }
  return grant;
}

/** How the signed-in user confirms a host action. */
export type StepUpMethod = { method: 'password' } | { method: 'sso'; provider: string };

/** Asks the server whether the user has a password or confirms at their provider. */
export async function fetchStepUpMethod(): Promise<StepUpMethod> {
  const body: unknown = await api.get<unknown>('/api/v1/auth/step-up/method');
  if (typeof body === 'object' && body !== null && 'method' in body && body.method === 'sso') {
    const provider = 'provider' in body && typeof body.provider === 'string' ? body.provider : '';
    return { method: 'sso', provider };
  }
  return { method: 'password' };
}

/** How often the dialog asks whether the provider has answered. */
export const SSO_STEP_UP_POLL_MS = 1500;
/** The server's ceremony lifetime (pkg/oidc CeremonyTTL): stop asking after it. */
const SSO_STEP_UP_TIMEOUT_MS = 10 * 60 * 1000;

const sleep = (ms: number, signal: AbortSignal): Promise<void> =>
  new Promise((resolve, reject) => {
    const timer = setTimeout(resolve, ms);
    signal.addEventListener('abort', () => {
      clearTimeout(timer);
      reject(signal.reason);
    });
  });

/**
 * Re-confirms an account single sign-on created (stepup_sso.go): sends the
 * already-open sign-in window to the identity provider, then asks the server
 * until the provider has answered and returns the step-up token. Pending is a
 * 409; any other refusal ends it.
 */
export async function confirmWithIdentityProvider(
  popup: Window,
  signal: AbortSignal,
): Promise<StepUpGrant> {
  const started: unknown = await api.post<unknown>('/api/v1/auth/step-up/sso', {});
  if (
    typeof started !== 'object' ||
    started === null ||
    !('authUrl' in started) ||
    !('state' in started) ||
    typeof started.authUrl !== 'string' ||
    typeof started.state !== 'string'
  ) {
    throw new Error('The step-up answer carried no sign-in address.');
  }
  popup.location.href = started.authUrl;
  const deadline = Date.now() + SSO_STEP_UP_TIMEOUT_MS;
  for (;;) {
    await sleep(SSO_STEP_UP_POLL_MS, signal);
    try {
      const grant: unknown = await api.post<unknown>('/api/v1/auth/step-up/sso/claim', {
        state: started.state,
      });
      if (!isStepUpGrant(grant)) {
        throw new Error('The step-up answer carried no token.');
      }
      return grant;
    } catch (err) {
      if (!(err instanceof ApiError) || err.status !== 409 || Date.now() > deadline) {
        throw err;
      }
    }
  }
}
