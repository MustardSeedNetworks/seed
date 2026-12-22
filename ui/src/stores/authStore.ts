/**
 * The browser's view of the session. The tokens live in httpOnly cookies, so
 * nothing here holds one: the auth gate's probe (components/auth/gateAdapter.ts)
 * asks the daemon whether the cookies are good and records the answer, and the
 * API client reports a session it lost.
 */

import { create } from 'zustand';
import { ApiError, api, beginSession, clearCSRFToken } from '../api';
import i18n from '../i18n';
import { LogComponents, logger } from '../lib/logger';

interface AuthState {
  isAuthenticated: boolean;
  /** Why the sign-in page is showing: the session expired, or the password changed. */
  notice: string | null;
  /** Why the single sign-on callback refused, from its `?sso_error=` redirect. */
  ssoError: string | null;
}

interface AuthActions {
  /** The daemon accepted the cookies: the app may load. */
  markSignedIn: () => void;
  /**
   * Ends the session on the server, then here. Resolves false when the server
   * could not confirm it, and then the session stays: a signed-out screen over
   * a session that still works would be a lie.
   */
  logout: () => Promise<boolean>;
  /** The session is over on the server; does nothing when none was held. */
  expireSession: (notice?: string) => void;
  /** A sign-in attempt spends what the page said about the last one. */
  clearMessages: () => void;
}

/** Reads the refusal once per page load and takes it out of the address bar. */
function takeSsoError(): string | null {
  const error = new URLSearchParams(window.location.search).get('sso_error');
  if (error !== null) {
    window.history.replaceState(window.history.state, '', window.location.pathname);
  }
  return error;
}

export const useAuthStore = create<AuthState & AuthActions>()((set, get) => ({
  isAuthenticated: false,
  notice: null,
  ssoError: takeSsoError(),

  markSignedIn: () => {
    // A 401 still in flight from an earlier session must not end this one (#2204).
    beginSession();
    set({ isAuthenticated: true, notice: null, ssoError: null });
  },

  logout: async () => {
    // The server revokes the refresh token it is sent even when the access
    // cookie has expired. A 401 means neither token was accepted, so refresh
    // once and retry; any other refusal leaves the session possibly live.
    const post = async (path: string): Promise<'ok' | 'unauthorized' | 'failed'> => {
      try {
        await api.post<unknown>(path);
        return 'ok';
      } catch (err) {
        logger.error(LogComponents.AUTH, 'Sign-out request failed', err, { endpoint: path });
        return err instanceof ApiError && err.status === 401 ? 'unauthorized' : 'failed';
      }
    };
    let outcome = await post('/api/v1/auth/logout');
    if (outcome === 'unauthorized') {
      await post('/api/v1/auth/refresh');
      outcome = await post('/api/v1/auth/logout');
    }
    if (outcome !== 'ok') {
      return false;
    }
    clearCSRFToken();
    set({ isAuthenticated: false, notice: null });
    return true;
  },

  expireSession: (notice) => {
    if (!get().isAuthenticated) {
      return;
    }
    clearCSRFToken();
    logger.warn(LogComponents.AUTH, 'Session expired');
    set({ isAuthenticated: false, notice: notice ?? i18n.t('security:signIn.sessionExpired') });
  },

  clearMessages: () => set({ notice: null, ssoError: null }),
}));
