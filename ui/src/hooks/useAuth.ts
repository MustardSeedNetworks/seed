/**
 * Authentication Hook
 *
 * Manages user authentication state using secure httpOnly cookies.
 *
 * Features:
 * - Cookie-based authentication (XSS protection via httpOnly cookies)
 * - Automatic token refresh using refresh tokens
 * - Login/logout functionality
 * - Loading and error state management
 * - Automatic session restoration on mount
 * - Session expiration with cleanup callback
 * - Connected state tracking
 *
 * Security:
 * - Tokens stored in httpOnly cookies (not accessible to JavaScript)
 * - Short-lived access tokens (15min) with long-lived refresh tokens (7 days)
 * - Automatic refresh on token expiration
 * - CSRF protection via SameSite=Strict cookies
 *
 * The hook automatically:
 * - Checks authentication status on mount by calling backend
 * - Refreshes expired access tokens transparently
 * - Clears old localStorage keys for migration
 *
 * Usage:
 * ```typescript
 * const { isAuthenticated, login, logout, expireSession, clearError } = useAuth();
 *
 * const handleLogin = async () => {
 *   const success = await login(username, password);
 *   if (success) {
 *     // User authenticated
 *   }
 * };
 * ```
 */

import { responseToApiError, toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useEffect, useRef, useState } from 'react';
import { ApiError, beginSession, clearCSRFToken } from '../api';
import { LogComponents, logger } from '../lib/logger';
import type { LoginResponse } from '../types/generated/login-response';

/** Internal authentication state */
/**
 * LoginOutcome distinguishes a finished login from one that still needs a
 * second factor. A boolean could not: `mfaRequired` comes back on a 200 with no
 * access token, so "not an error" and "logged in" are different answers.
 */
export type LoginOutcome =
  | { status: 'ok' }
  | { status: 'mfa-required'; mfaToken: string; username: string }
  | { status: 'error'; error: ActionErrorValue; reason: AuthFailureReason };

/** SecondFactorOutcome is LoginOutcome without the "needs another step" case. */
export type SecondFactorOutcome =
  | { status: 'ok' }
  | { status: 'error'; error: ActionErrorValue; reason: AuthFailureReason };

interface AuthState {
  isAuthenticated: boolean;
  token: string | null; // Access token for WebSocket connections (short-lived)
  username: string | null;
}

// The generated type, not a hand-written copy. The local one declared only
// token and expires, so `data.mfaRequired` would not compile — the second
// factor was unimplementable here without anyone noticing the type was the
// reason (#2391, and the class of #2385's hand-typed wire interfaces).

/** Return value from useAuth hook */
interface UseAuthReturn {
  isAuthenticated: boolean;
  token: string | null;
  username: string | null;
  /** Whether connected to the backend */
  connected: boolean;
  /** Attempt to login with credentials. Returns true on success. */
  login: (username: string, password: string) => Promise<LoginOutcome>;
  /**
   * completeSecondFactor finishes a login that returned mfaRequired, exchanging
   * the one-time mfaToken and a TOTP code for a real session.
   */
  completeSecondFactor: (mfaToken: string, code: string) => Promise<SecondFactorOutcome>;
  /**
   * Logout. The session is shown as signed out only after the server revoked
   * it; when it cannot be confirmed, the session stays and logoutFailed is set.
   */
  logout: () => Promise<void>;
  /** True when the last logout could not be confirmed by the server */
  logoutFailed: boolean;
  /** Expire the session with an optional message (clears state, shows error) */
  expireSession: (message?: string) => void;
  /** Refresh the access token (for SSE/WebSocket reconnection). Returns new token or null. */
  refreshToken: () => Promise<string | null>;
  /** True while login request is in progress */
  isLoading: boolean;
  /** Why the session ended (expiry); a failed sign-in is reported by its outcome. */
  error: ActionErrorValue | null;
  /** Clear the login error */
  clearError: () => void;
  /** Set connected state */
  setConnected: (connected: boolean) => void;
  /** Polling interval ref (for cleanup on session expire) */
  pollingIntervalRef: React.MutableRefObject<number | null>;
}

const API_BASE: string = import.meta.env.VITE_API_BASE || '';

// localStorage keys to clear on mount (migrated to httpOnly cookies)
const LEGACY_KEYS: string[] = ['seed-token', 'seed-token-expiry', 'seed-username'];

/**
 * Clears old localStorage keys from cookie migration.
 * Runs automatically on mount to clean up legacy token storage.
 */
function clearLegacyStorage(): void {
  for (const key of LEGACY_KEYS) {
    localStorage.removeItem(key);
  }
}

/**
 * How long a login request may hang before it is abandoned.
 *
 * Long enough for a slow but working server, short enough that an operator
 * facing an unresponsive one gets an error rather than a form that never
 * re-enables.
 */
const LOGIN_TIMEOUT_MS = 15_000;

/**
 * postAuth sends one credential exchange and returns the parsed response.
 * A non-2xx answer rejects with an ApiError built from the server's own body,
 * so a lockout, a 500 and a wrong password stay distinguishable.
 */
async function postAuth(
  path: string,
  body: Record<string, string>,
  signal: AbortSignal,
): Promise<LoginResponse> {
  const response = await fetch(`${API_BASE}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    credentials: 'include', // Receive httpOnly cookies
    body: JSON.stringify(body),
    // Without a deadline a server that accepts the connection and never
    // answers leaves this promise pending, so isLoading stays true, the submit
    // button stays disabled and no error is ever shown -- the form is simply
    // stuck, with no way to retry.
    signal,
  });
  if (!response.ok) {
    const error = await responseToApiError(response);
    throw new ApiError(response.status, error, null);
  }
  return response.json() as Promise<LoginResponse>;
}

/** Why a credential exchange failed, as the sign-in form words it. */
export type AuthFailureReason = 'invalid-credentials' | 'rate-limited' | 'unavailable';

/**
 * The failure reason for a server code. Anything
 * the server could not answer (unavailable, internal, unreachable, network)
 * is "unavailable": the credentials were never judged.
 */
export function authFailureReason(code: string): AuthFailureReason {
  switch (code) {
    case 'unauthenticated':
    case 'permission_denied':
    case 'invalid_input':
      return 'invalid-credentials';
    case 'rate_limited':
      return 'rate-limited';
    default:
      return 'unavailable';
  }
}

interface Failure {
  status: 'error';
  error: ActionErrorValue;
  reason: AuthFailureReason;
}

/** What a rejected credential exchange reads as; the deadline outranks the thrown error. */
function authFailure(err: unknown, deadline: AbortSignal): Failure {
  if (deadline.aborted) {
    return {
      status: 'error',
      reason: 'unavailable',
      error: {
        code: 'unavailable',
        message: 'The server did not respond.',
        hint: 'Check the connection and that the service is running, then try again.',
      },
    };
  }
  const error = toApiError(err);
  return { status: 'error', reason: authFailureReason(error.code), error };
}

/**
 * Custom hook for managing user authentication state.
 *
 * Provides login/logout functionality and tracks authentication state.
 * Automatically checks session validity on mount via backend API.
 *
 * @returns Authentication state and control functions
 */
export function useAuth(): UseAuthReturn {
  // Internal authentication state
  const [state, setState] = useState<AuthState>({
    isAuthenticated: false,
    token: null,
    username: null,
  });
  const [isLoading, setIsLoading] = useState(true); // Start as loading while checking session
  const [error, setError] = useState<ActionErrorValue | null>(null);
  const [logoutFailed, setLogoutFailed] = useState(false);
  const [connected, setConnected] = useState(false);
  const pollingIntervalRef = useRef<number | null>(null);
  // Guards the mount-time /api/v1/status probe from clobbering an explicit
  // login. The probe is fired once on mount while unauthenticated; under
  // backend contention its (401) response can resolve AFTER the user has
  // logged in, and its setState({isAuthenticated:false}) would bounce the SPA
  // back to the login page. login() flips this so a late probe result is
  // ignored. Fixes the rotating E2E flake (seed#1593) and the real
  // load-then-login-fast bounce it mirrors.
  const loginSupersededProbeRef = useRef(false);

  // Expire session handler - clears state and shows error message
  const expireSession = (message = 'Session expired. Please sign in again.') => {
    // Clear any polling intervals
    if (pollingIntervalRef.current !== null) {
      clearInterval(pollingIntervalRef.current);
      pollingIntervalRef.current = null;
    }

    // Clear CSRF token
    clearCSRFToken();

    // Reset authentication state
    setState({
      isAuthenticated: false,
      token: null,
      username: null,
    });
    setConnected(false);
    setError({ message });

    logger.warn(LogComponents.AUTH, 'Session expired', { message });
  };

  // Clear error handler
  const clearError = () => {
    setError(null);
  };

  /**
   * Effect: Check authentication status on mount
   *
   * Calls backend API to verify session (cookies sent automatically).
   * Clears legacy localStorage keys from migration.
   * fixes #678 - standardized error handling with logger
   */
  useEffect(() => {
    clearLegacyStorage();

    // Check if we're authenticated by calling a protected endpoint
    fetch(`${API_BASE}/api/v1/status`, {
      credentials: 'include', // Send cookies
    })
      .then((response) => {
        // A login that started after this probe is authoritative — never let a
        // late/stale probe result override it (seed#1593).
        if (loginSupersededProbeRef.current) {
          return;
        }
        if (response.ok) {
          // A cookie session is already live: this client holds one without
          // having run login() this page load. Tell the API client so a later
          // 401 is recognised as a real expiry — it refuses to expire a
          // session that was never established (#2643).
          beginSession();
          // Authenticated - we don't have username from /api/v1/status, will be set on login
          setState({
            isAuthenticated: true,
            token: null, // Will be set on login for SSE
            username: null,
          });
          setConnected(true);
        } else {
          // Not authenticated
          setState({
            isAuthenticated: false,
            token: null,
            username: null,
          });
          setConnected(false);
        }
      })
      .catch((err) => {
        // A login that started after this probe is authoritative (seed#1593).
        if (loginSupersededProbeRef.current) {
          return;
        }
        // Error checking auth, assume not authenticated
        // fixes #678 - added logging for auth check errors
        logger.error(LogComponents.AUTH, 'Failed to check authentication status', err, {
          endpoint: '/api/v1/status',
        });
        setState({
          isAuthenticated: false,
          token: null,
          username: null,
        });
        setConnected(false);
      })
      .finally(() => {
        // A login that started after this probe owns the loading flag too, not
        // just the auth state above: clearing it here re-enables the submit
        // button and stops the spinner while the login is still in flight.
        if (loginSupersededProbeRef.current) {
          return;
        }
        setIsLoading(false);
      });
  }, []);

  const login = async (username: string, password: string): Promise<LoginOutcome> => {
    // From here on, the mount-time /status probe must not override our result:
    // an explicit login is authoritative even if the probe resolves later.
    loginSupersededProbeRef.current = true;
    setIsLoading(true);
    setError(null);

    // Created here so the catch can ask the signal whether OUR deadline
    // fired. The rejection's name is not reliable for this: Chromium raises
    // TimeoutError, WebKit raises AbortError, and matching on the name meant
    // Safari users got WebKit's internal "Fetch is aborted" text instead of
    // the sentence written for them. Nothing else can abort this signal.
    const deadline = AbortSignal.timeout(LOGIN_TIMEOUT_MS);

    let data: LoginResponse;
    try {
      data = await postAuth('/api/v1/auth/login', { username, password }, deadline);
    } catch (err) {
      // fixes #678 - added structured error logging for login failures
      logger.error(LogComponents.AUTH, 'Login failed', err, {
        endpoint: '/api/v1/auth/login',
        username,
      });
      setIsLoading(false);
      return authFailure(err, deadline);
    }
    setIsLoading(false);

    // A user with a second factor enrolled gets no access token here, only a
    // one-time mfaToken to exchange. Treating that as a successful login left
    // the app "authenticated" with an empty token, so every request failed
    // and the account looked bricked (#2391).
    if (data.mfaRequired === true) {
      if (!data.mfaToken) {
        return {
          status: 'error',
          reason: 'unavailable',
          error: {
            code: 'internal',
            message: 'The server asked for a second factor but issued no token to complete it.',
            hint: 'Try signing in again. If it keeps happening, report it with the request ID from the service log.',
          },
        };
      }
      logger.info(LogComponents.AUTH, 'Login requires a second factor', { username });
      return { status: 'mfa-required', mfaToken: data.mfaToken, username };
    }

    // Open a new session generation before any request can be issued against
    // it, so a 401 still in flight from the previous session cannot expire
    // this one (#2204).
    beginSession();

    // Backend sets httpOnly cookies automatically
    // Store access token in memory ONLY for SSE/WebSocket connections
    setState({
      isAuthenticated: true,
      token: data.token ?? null, // Access token for SSE (short-lived, 15min)
      username,
    });
    setConnected(true);

    logger.info(LogComponents.AUTH, 'User logged in successfully', {
      username,
    });
    return { status: 'ok' };
  };

  const completeSecondFactor = async (
    mfaToken: string,
    code: string,
  ): Promise<SecondFactorOutcome> => {
    setIsLoading(true);
    setError(null);

    const deadline = AbortSignal.timeout(LOGIN_TIMEOUT_MS);
    let data: LoginResponse;
    try {
      data = await postAuth('/api/v1/auth/login/totp', { mfaToken, code }, deadline);
    } catch (err) {
      logger.error(LogComponents.AUTH, 'Second factor failed', err, {
        endpoint: '/api/v1/auth/login/totp',
      });
      setIsLoading(false);
      return authFailure(err, deadline);
    }
    setIsLoading(false);

    if (!data.token) {
      const rejected: ActionErrorValue = {
        code: 'unauthenticated',
        message: 'The verification code was not accepted.',
        hint: 'Enter the current code from your authenticator app.',
      };
      logger.error(LogComponents.AUTH, 'Second factor failed', new Error(rejected.message), {
        endpoint: '/api/v1/auth/login/totp',
      });
      return { status: 'error', reason: 'invalid-credentials', error: rejected };
    }

    beginSession();
    setState({ isAuthenticated: true, token: data.token, username: '' });
    setConnected(true);
    logger.info(LogComponents.AUTH, 'Second factor accepted');

    return { status: 'ok' };
  };

  const logout = async (): Promise<void> => {
    const currentUsername = state.username;
    const post = (path: string): Promise<Response | null> =>
      fetch(`${API_BASE}${path}`, { method: 'POST', credentials: 'include' }).catch(
        (err: unknown) => {
          logger.error(LogComponents.AUTH, 'Logout request failed', err, { endpoint: path });
          return null;
        },
      );

    // The server revokes the refresh token it is sent even when the access
    // cookie has expired. A 401 here means neither token was accepted, so
    // refresh once and retry; anything else that is not a success leaves the
    // session possibly live, and the user is told rather than shown a
    // signed-out screen over a session that still works.
    let response = await post('/api/v1/auth/logout');
    if (response?.status === 401) {
      await post('/api/v1/auth/refresh');
      response = await post('/api/v1/auth/logout');
    }
    if (!response?.ok) {
      logger.warn(LogComponents.AUTH, 'Logout could not be confirmed', {
        status: response?.status,
        username: currentUsername,
      });
      setLogoutFailed(true);
      return;
    }

    if (pollingIntervalRef.current !== null) {
      clearInterval(pollingIntervalRef.current);
      pollingIntervalRef.current = null;
    }
    setLogoutFailed(false);
    setState({ isAuthenticated: false, token: null, username: null });
    setConnected(false);
    clearCSRFToken();
    // Clear legacy auth keys synchronously on logout as well as on mount, so a
    // read straight after logout never sees stale tokens.
    clearLegacyStorage();
    logger.info(LogComponents.AUTH, 'User logged out successfully', { username: currentUsername });
  };

  /**
   * Refresh the access token using the refresh token cookie.
   * Returns the new access token if successful, null otherwise.
   * This is used by WebSocket to get a fresh token for reconnection.
   */
  const refreshToken = async (): Promise<string | null> => {
    // Fixes #718: any refresh-failure path must drop auth state so the UI
    // doesn't keep showing an authenticated session with a stale token.
    const clearAuthState = (): void => {
      setState({ isAuthenticated: false, token: null, username: null });
      setConnected(false);
      clearCSRFToken();
    };

    try {
      const response = await fetch(`${API_BASE}/api/v1/auth/refresh`, {
        method: 'POST',
        credentials: 'include', // Send refresh token cookie
      });

      if (!response.ok) {
        logger.warn(LogComponents.AUTH, 'Token refresh failed', {
          status: response.status,
        });
        clearAuthState();
        return null;
      }

      const data: LoginResponse = await (response.json() as Promise<LoginResponse>);

      // The generated type makes token optional, because a login that needs a
      // second factor returns none. A refresh that answers without one has not
      // refreshed anything, so treat it as a failure rather than storing null.
      if (!data.token) {
        logger.warn(LogComponents.AUTH, 'Token refresh returned no token');
        clearAuthState();

        return null;
      }
      const refreshedToken = data.token;

      setState((prev) => ({
        ...prev,
        token: refreshedToken,
      }));

      logger.info(LogComponents.AUTH, 'Token refreshed successfully');

      return refreshedToken;
    } catch (err) {
      logger.error(LogComponents.AUTH, 'Token refresh error', err);
      clearAuthState();
      return null;
    }
  };

  return {
    isAuthenticated: state.isAuthenticated,
    token: state.token,
    username: state.username,
    connected,
    login,
    completeSecondFactor,
    logout,
    logoutFailed,
    expireSession,
    refreshToken,
    isLoading,
    error,
    clearError,
    setConnected,
    pollingIntervalRef,
  };
}
