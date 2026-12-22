import { isStepUpGrant, type StepUpGrant } from '@mustardseednetworks/auth-ui/stepup';
import { ApiError, api } from './client';

/**
 * Re-checks the signed-in user's password for one guarded action (D-SEED-124).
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

/** How the signed-in user confirms a guarded action. */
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
export const SSO_STEP_UP_POLL_MS = 2000;
/** The server's ceremony lifetime (pkg/oidc CeremonyTTL): stop asking after it. */
const SSO_STEP_UP_TIMEOUT_MS = 10 * 60 * 1000;

const sleep = (ms: number, signal: AbortSignal): Promise<void> =>
  new Promise((resolve, reject) => {
    const timer = setTimeout(resolve, ms);
    signal.addEventListener(
      'abort',
      () => {
        clearTimeout(timer);
        reject(signal.reason);
      },
      { once: true },
    );
  });

function isStepUpStart(
  body: unknown,
): body is { authUrl: string; state: string; claimSecret: string } {
  return (
    typeof body === 'object' &&
    body !== null &&
    'authUrl' in body &&
    'state' in body &&
    'claimSecret' in body &&
    typeof body.authUrl === 'string' &&
    typeof body.state === 'string' &&
    typeof body.claimSecret === 'string'
  );
}

/**
 * Re-confirms an account single sign-on created (stepup_sso.go): sends the
 * already-open sign-in window to the identity provider, then asks the server
 * until the provider has answered and returns the step-up token. Pending is a
 * 409 and a rate limit waits out its Retry-After; any other refusal, a
 * provider error included, ends it.
 *
 * A closed window is reported once through `onPopupClosed` but does not end
 * the wait: a provider page that sets Cross-Origin-Opener-Policy makes the
 * window read as closed while it is still open. The dialog's Cancel ends it.
 */
export async function confirmWithIdentityProvider(
  popup: Window,
  signal: AbortSignal,
  onPopupClosed: () => void,
): Promise<StepUpGrant> {
  const started: unknown = await api.post<unknown>('/api/v1/auth/step-up/sso', {});
  if (!isStepUpStart(started)) {
    throw new Error('The step-up answer carried no sign-in address.');
  }
  popup.location.href = started.authUrl;
  const deadline = Date.now() + SSO_STEP_UP_TIMEOUT_MS;
  let delay = SSO_STEP_UP_POLL_MS;
  let closedReported = false;
  for (;;) {
    await sleep(delay, signal);
    delay = SSO_STEP_UP_POLL_MS;
    if (popup.closed && !closedReported) {
      closedReported = true;
      onPopupClosed();
    }
    try {
      // The claim secret goes in the body only: it proves this page began
      // the step-up, and survives a token refresh during the round trip.
      const grant: unknown = await api.post<unknown>('/api/v1/auth/step-up/sso/claim', {
        state: started.state,
        claimSecret: started.claimSecret,
      });
      if (!isStepUpGrant(grant)) {
        throw new Error('The step-up answer carried no token.');
      }
      return grant;
    } catch (err) {
      const waiting = err instanceof ApiError && (err.status === 409 || err.status === 429);
      if (!waiting || Date.now() > deadline) {
        throw err;
      }
      if (err.status === 429 && err.retryAfter !== undefined) {
        delay = Math.max(delay, err.retryAfter * 1000);
      }
    }
  }
}
