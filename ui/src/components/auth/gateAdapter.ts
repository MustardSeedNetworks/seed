/** The auth gate's probe: whether a page load meets setup, sign-in or the app. */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { AuthGateAdapter, GateState } from '@mustardseednetworks/auth-ui/signin';
import type { TFunction } from 'i18next';
import { api, SessionExpiredError } from '../../api';
import { useAuthStore } from '../../stores/authStore';
import { fetchSetupStatus } from '../setup/setupStatus';
import { rateLimited } from './authCopy';

/** Where an installer's first-run link (roots setupcode.Link) lands. */
const SETUP_PATH = '/setup';

/**
 * Setup first, then the session. The 503 of an install that could not write its
 * setup code still shows the setup page, which gives the reason and Retry,
 * instead of a sign-in form for an account that does not exist yet.
 */
async function probe(signal: AbortSignal): Promise<GateState> {
  try {
    if ((await fetchSetupStatus(signal)).needsSetup) {
      return 'setup';
    }
  } catch (err) {
    if (toApiError(err).status === 503) {
      return 'setup';
    }
    throw err;
  }
  // The app has no /setup page: once setup is over, a first-run link that is
  // opened again goes to the dashboard rather than Not Found.
  if (window.location.pathname === SETUP_PATH) {
    window.history.replaceState(window.history.state, '', '/');
  }
  try {
    // The client refreshes a lapsed access token once before it gives up (#4407).
    await api.get<unknown>('/api/v1/users/me', { signal });
  } catch (err) {
    if (err instanceof SessionExpiredError) {
      return 'signed-out';
    }
    throw err;
  }
  useAuthStore.getState().markSignedIn();
  return 'signed-in';
}

export function createAuthGateAdapter(t: TFunction<readonly ['security']>): AuthGateAdapter {
  return {
    probe,
    copy: {
      checking: t('security:gate.checking'),
      unreachable: t('security:gate.unreachable'),
      rateLimited: (seconds) => rateLimited(t, seconds),
      retry: t('security:gate.retry'),
    },
    testIds: { checking: 'auth-checking', unreachable: 'auth-unreachable', retry: 'auth-retry' },
  };
}
