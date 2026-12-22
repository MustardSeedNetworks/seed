/**
 * API Client Library
 *
 * Provides a centralized HTTP client for communicating with the Seed backend API.
 *
 * Features:
 * - Cookie-based authentication (httpOnly cookies)
 * - Automatic token refresh on expiration
 * - Session expiration handling with callback mechanism
 * - Type-safe request/response handling
 * - Support for GET, POST, PUT, DELETE operations
 * - Automatic JSON serialization/deserialization
 *
 * Usage:
 * ```typescript
 * import { api } from './api';
 *
 * // GET request
 * const data = await api.get<MyType>('/api/v1/endpoint');
 *
 * // POST request with body
 * const result = await api.post<Response>('/api/v1/endpoint', { key: 'value' });
 * ```
 *
 * Session Management:
 * The API client automatically handles 401 Unauthorized responses by attempting
 * token refresh. If refresh fails, invokes session expired callback.
 */

import {
  type ApiErrorCode,
  apiErrorFromBody,
  type ApiError as FleetApiError,
} from '@mustardseednetworks/auth-ui/errors';
import { isStepUpRequired } from '@mustardseednetworks/auth-ui/stepup';
import { describeThrown, LogComponents, logger } from '../lib/logger';

// API base URL - can be overridden via VITE_API_BASE environment variable
const API_BASE: string = import.meta.env.VITE_API_BASE || '';

/** Callback function invoked when session expires (401 response after refresh attempt) */
type SessionExpiredCallback = () => void;

/**
 * Thrown by {@link handleResponse} when a 401 survives a refresh attempt (or
 * refresh itself fails). Callers that need to distinguish "the session ended,
 * the global session-expired flow is already handling it" from any other
 * request failure should check `instanceof SessionExpiredError` rather than
 * matching on the error message.
 */
export class SessionExpiredError extends Error {
  constructor() {
    super('Session expired');
    this.name = 'SessionExpiredError';
  }
}

/**
 * Thrown for every non-2xx response other than an expired session. It is the
 * fleet error shape (roots `ApiError`, ADR-0006): a closed-set `code`,
 * what happened (`message`), the next step (`hint`), the input at fault
 * (`field`) and the `requestId` the server logged the cause under, so a screen
 * passes it to `ActionError` as it is and branches on `code` or `field`, never
 * on the message text.
 *
 * A body that is not the fleet shape (a proxy's HTML, a plain-text reply)
 * still yields a message and a hint naming the status, never a bare "API
 * error". `body` is the parsed JSON for the rare caller that needs more.
 */
export class ApiError extends Error implements FleetApiError {
  readonly status: number;
  readonly code: ApiErrorCode;
  readonly hint: string | undefined;
  readonly field: string | undefined;
  /** The `X-Request-ID` the server logged this request under. */
  readonly requestId: string | undefined;
  /** Seconds to wait before retrying, for `rate_limited` and `unavailable`. */
  readonly retryAfter: number | undefined;
  readonly body: unknown;

  constructor(status: number, error: FleetApiError, body: unknown) {
    super(error.message);
    this.name = 'ApiError';
    this.status = status;
    this.code = error.code;
    this.hint = error.hint;
    this.field = error.field;
    this.requestId = error.requestId;
    this.retryAfter = error.retryAfter;
    this.body = body;
  }
}

/** Global session expired callback - set via setSessionExpiredCallback */
let onSessionExpired: SessionExpiredCallback | null = null;

/**
 * Monotonic session generation, incremented by beginSession() on every
 * successful login.
 *
 * A 401 is only evidence that *the session the request was issued under* is
 * gone. Without this counter a response that lands after the user has logged in
 * again expires the session that replaced it — the user is returned to the login
 * form reading "Session expired" moments after a successful login (#2204).
 */
let sessionGeneration = 0;

/** Promise to track ongoing refresh attempts and prevent race conditions */
let refreshPromise: Promise<boolean> | null = null;

/** CSRF token cache - fetched once after login, used for all state-changing requests */
let csrfToken: string | null = null;

/**
 * In-flight CSRF fetch, so concurrent callers share one mint.
 *
 * `GET /auth/csrf` calls roots' `Manager.Generate`, which *replaces* the
 * session's stored token, so two concurrent fetches leave the first caller
 * holding a token the server has already discarded. Two mutations that both
 * 401 wake from the same refresh and both need a token, which is exactly that
 * race — so they queue behind one fetch, the way refreshPromise queues refreshes.
 */
let csrfFetchPromise: Promise<string | null> | null = null;

/** CSRF token header name - must match backend auth.CSRFHeaderName */
const CSRF_HEADER_NAME = 'X-CSRF-Token';

/**
 * The pre-session endpoints, mirroring `isCSRFExemptPath` in
 * `internal/auth/csrf.go`. A request to one of these runs before the user holds
 * an access token, so there is no session to mint a CSRF token against and no
 * session to expire — the flag suppresses both the token header and the 401
 * refresh-and-retry.
 *
 * It is an exact-match set, not a `/api/v1/auth/` prefix. The prefix also caught
 * the MFA *enrolment* routes, which the server does protect, so `totp/setup`,
 * `totp/verify`, `totp/disable` and `webauthn/register/{begin,finish}` went out
 * bare and came back `403 CSRF token required` — MFA could not be enabled from
 * the UI at all (#2725). Mirror image of #2632, which was the same prefix bug
 * on `/api/v1/sso/`.
 */
const PRE_SESSION_ENDPOINTS: ReadonlySet<string> = new Set([
  '/api/v1/auth/login',
  '/api/v1/auth/refresh',
  '/api/v1/auth/logout',
  '/api/v1/auth/login/totp',
  '/api/v1/auth/webauthn/login/begin',
  '/api/v1/auth/webauthn/login/finish',
  '/api/v1/recovery/complete',
  '/api/v1/recovery/passkey/begin',
  '/api/v1/recovery/passkey/finish',
  '/api/v1/recovery/passkey/complete',
]);

/** Whether an endpoint runs before the user holds a session. */
function isPreSessionEndpoint(endpoint: string): boolean {
  return PRE_SESSION_ENDPOINTS.has(endpoint);
}

/**
 * Registers a callback to be invoked when the API returns a 401 Unauthorized response
 * and token refresh fails. Typically used to logout the user and redirect to the login page.
 *
 * @param callback - Function to call when session expires
 */
export function setSessionExpiredCallback(callback: SessionExpiredCallback | null): void {
  onSessionExpired = callback;
}

/**
 * Attempts to refresh the access token using the refresh token cookie.
 * Returns true if refresh succeeded, false otherwise.
 *
 * Uses a mutex pattern to prevent multiple simultaneous refresh attempts.
 * If a refresh is already in progress, waits for it to complete instead of
 * making duplicate requests.
 */
async function refreshAccessToken(): Promise<boolean> {
  // If refresh is already in progress, wait for it to complete
  const existingPromise: Promise<boolean> | null = refreshPromise;
  if (existingPromise !== null) {
    return existingPromise;
  }

  // Start new refresh attempt
  const newPromise: Promise<boolean> = (async (): Promise<boolean> => {
    try {
      const response = await fetch(`${API_BASE}/api/v1/auth/refresh`, {
        method: 'POST',
        credentials: 'include', // Send refresh token cookie
        // A reload must not lose the answer: the server has already spent the
        // old refresh token, and the new one comes in this response's cookies.
        keepalive: true,
      });
      if (response.ok) {
        // The server keys CSRF tokens by the bearer (auth.GetSessionIDFromRequest
        // → csrf.SessionKey), and a refresh mints a new JWT, so the cached token
        // belongs to a session key that no longer exists. Cleared here rather
        // than after the await so a second caller waiting on this same promise
        // cannot resume and reuse it (#2633).
        csrfToken = null;
      }
      return response.ok;
    } catch (err) {
      logger.warn(LogComponents.AUTH, 'Token refresh request failed', {
        error: describeThrown(err),
      });
      return false;
    }
  })();
  refreshPromise = newPromise;

  // Clear the promise when done (success or failure)
  const result: boolean = await newPromise;
  refreshPromise = null;
  return result;
}

/**
 * Fetches a CSRF token from the backend.
 * Called automatically on first state-changing request after login.
 * Token is cached and reused for subsequent requests.
 *
 * @returns Promise resolving to CSRF token or null if fetch fails
 */
function fetchCsrfToken(): Promise<string | null> {
  const existingPromise: Promise<string | null> | null = csrfFetchPromise;
  if (existingPromise !== null) {
    return existingPromise;
  }

  const newPromise: Promise<string | null> = (async (): Promise<string | null> => {
    try {
      const response = await fetch(`${API_BASE}/api/v1/auth/csrf`, {
        method: 'GET',
        credentials: 'include', // Send auth cookies
      });
      if (response.ok) {
        const data: { token: string } = await (response.json() as Promise<{ token: string }>);
        csrfToken = data.token;
        return csrfToken;
      }
      return null;
    } catch (err) {
      logger.warn(LogComponents.AUTH, 'CSRF token request failed', { error: describeThrown(err) });
      return null;
    } finally {
      csrfFetchPromise = null;
    }
  })();
  csrfFetchPromise = newPromise;
  return newPromise;
}

/**
 * Gets the current CSRF token, fetching if needed.
 * Returns null if user is not authenticated.
 */
function getCsrfToken(): Promise<string | null> {
  if (csrfToken) {
    return Promise.resolve(csrfToken);
  }
  return fetchCsrfToken();
}

/** The header a guarded action carries its password step-up token in. */
export const STEP_UP_HEADER = 'X-Seed-Step-Up';

/**
 * Asks the signed-in user to re-enter their password and resolves with a
 * step-up token, or null when they cancel. Registered by StepUpDialog.
 */
export type StepUpPrompt = () => Promise<string | null>;

let stepUpPrompt: StepUpPrompt | null = null;

/** Registers the prompt a guarded request uses; null unregisters it. */
export function setStepUpPrompt(prompt: StepUpPrompt | null): void {
  stepUpPrompt = prompt;
}

/**
 * Clears the cached CSRF token. Should be called on logout.
 */
export function clearCSRFToken(): void {
  csrfToken = null;
  csrfFetchPromise = null;
}

/** The two forms of Seed's certificate: a macOS profile, or a .crt for Windows and Linux. */
export type CertificateFormat = 'macos' | 'crt';

/**
 * Downloads Seed's certificate for the browser's own computer to install. The
 * route is public, so this works on the sign-in page before any session.
 */
export async function downloadCertificate(format: CertificateFormat): Promise<Blob> {
  const response = await fetch(`${API_BASE}/api/v1/certificate?format=${format}`);
  if (!response.ok) {
    throw await requestError(response);
  }
  return response.blob();
}

/**
 * Marks the start of a new authenticated session.
 *
 * Call on every successful login, and when a mount-time probe finds a session
 * already established by a cookie — both are how this client comes to hold
 * one. In-flight requests from a previous session can no longer expire the
 * new one, and a 401 collected before any call to this function is not an
 * expiry at all (#2643).
 */
export function beginSession(): void {
  sessionGeneration++;
}

/**
 * Parses a successful response. A 204 has no body, and the server answers
 * every successful DELETE that way (users, tokens, reports, schedules), so
 * parsing it threw "Unexpected end of JSON input" after the delete had
 * already happened and the caller reported a failure.
 *
 * T is the caller's claim about the body; a 204 has none, so its callers
 * type the call `void` or ignore the result.
 */
function responseBody<T>(response: Response): Promise<T> {
  if (response.status === 204) {
    return Promise.resolve(undefined as T);
  }
  return response.json() as Promise<T>;
}

/**
 * Builds the error for a non-2xx response from the server's own body, so the
 * operator reads what the server said ("CIDR overlaps an existing subnet",
 * with its next step) rather than a status code.
 */
async function requestError(response: Response): Promise<ApiError> {
  let body: unknown;
  try {
    body = JSON.parse(await response.clone().text());
  } catch {
    body = undefined;
  }
  const error = apiErrorFromBody(response.status, body, response.headers, response.statusText);
  return new ApiError(response.status, error, body);
}

/**
 * Handles API response processing including error handling and JSON parsing.
 *
 * Automatically attempts token refresh on 401 responses (except for auth endpoints).
 * Throws errors for non-2xx status codes.
 *
 * @param response - Fetch API Response object
 * @param isAuthEndpoint - If true, skips token refresh and session expiration handling
 * @param retryRequest - Optional function to retry the original request after token refresh
 * @returns Parsed JSON response data
 * @throws ApiError on non-2xx status codes, SessionExpiredError on session expiration
 */
async function handleResponse<T>(
  response: Response,
  isAuthEndpoint: boolean,
  retryRequest: (() => Promise<Response>) | undefined,
  issuedGeneration: number,
): Promise<T> {
  // Check for unauthorized access (token expired)
  if (response.status === 401 && !isAuthEndpoint) {
    // Attempt to refresh access token using refresh token cookie
    await refreshAccessToken();

    if (retryRequest) {
      // Retried even when this tab's refresh was refused: each refresh token
      // works once, so a tab that lost the race to another (a browser restoring
      // several Seed tabs) finds the winner's live session in the shared
      // cookies (#4407).
      const retryResponse = await retryRequest();
      if (retryResponse.ok) {
        return responseBody<T>(retryResponse);
      }
      // The retry reached the server under a live access token, so anything
      // other than a second 401 is an ordinary request error and must surface
      // as one. Reporting it as an expired session logged the operator out of
      // a valid session — a 403 from a stale CSRF token did exactly that
      // before the cache was cleared on refresh (#2633).
      if (retryResponse.status !== 401) {
        throw await requestError(retryResponse);
      }
    }

    // The retry was itself a 401. Only expire a session
    // this client actually held, and only the one this request was issued
    // under.
    //
    // Generation 0 means no session has been established in this page load,
    // so a 401 there is the ordinary unauthenticated answer — not an expiry.
    // Without that clause `issuedGeneration === sessionGeneration` compares
    // 0 to 0 and passes, and every pre-auth fetch (ProfileProvider wraps
    // <App> in main.tsx and queries /api/v1/profiles on mount) told a
    // first-time visitor "Session expired. Please sign in again." before they
    // had ever signed in (#2643).
    //
    // Above 0, a straggler from a session the user has already replaced must
    // not tear down its successor (#2204).
    if (sessionGeneration > 0 && issuedGeneration === sessionGeneration) {
      onSessionExpired?.();
    }
    throw new SessionExpiredError();
  }

  if (!response.ok) {
    throw await requestError(response);
  }

  return responseBody<T>(response);
}

/**
 * Issues a state-changing request, attaching the CSRF token the server expects.
 *
 * The token is read inside `makeRequest`, not captured before the first
 * attempt: a 401 retry runs after `refreshAccessToken` has dropped the cached
 * token, so the retry mints one keyed to the new bearer. Capturing it once sent
 * the old session's token to the retry and earned a 403 (#2633).
 */
async function mutate<T>(
  method: 'POST' | 'PUT' | 'PATCH' | 'DELETE',
  endpoint: string,
  body: unknown,
  init: RequestInit | undefined,
): Promise<T> {
  const isAuthEndpoint: boolean = isPreSessionEndpoint(endpoint);
  const issuedGeneration = sessionGeneration;

  let stepUpToken: string | null = null;
  const makeRequest = async (): Promise<Response> => {
    const headers: Headers = new Headers(
      method === 'DELETE' ? undefined : { 'Content-Type': 'application/json' },
    );
    const token: string | null = isAuthEndpoint ? null : await getCsrfToken();
    if (token) {
      headers.set(CSRF_HEADER_NAME, token);
    }
    for (const [key, value] of new Headers(init?.headers).entries()) {
      headers.set(key, value);
    }
    if (stepUpToken) {
      headers.set(STEP_UP_HEADER, stepUpToken);
    }

    return fetch(`${API_BASE}${endpoint}`, {
      ...init,
      method,
      credentials: 'include', // Send httpOnly cookies
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  };

  try {
    return await handleResponse<T>(
      await makeRequest(),
      isAuthEndpoint,
      makeRequest,
      issuedGeneration,
    );
  } catch (err) {
    // A guarded action wants the password re-entered: ask once, then send the
    // same request with the token. A cancelled prompt surfaces the refusal.
    if (!(err instanceof ApiError) || !isStepUpRequired(err, STEP_UP_HEADER) || !stepUpPrompt) {
      throw err;
    }
    stepUpToken = await stepUpPrompt();
    if (!stepUpToken) {
      throw err;
    }
    return handleResponse<T>(await makeRequest(), isAuthEndpoint, makeRequest, issuedGeneration);
  }
}

/**
 * API client object providing HTTP methods for backend communication.
 * All methods automatically include httpOnly cookie credentials.
 */
export const api = {
  /**
   * Performs a GET request to the specified endpoint.
   *
   * @param endpoint - API endpoint path (e.g., '/api/v1/network/status')
   * @returns Promise resolving to typed response data
   * @example
   * const status = await api.get<NetworkStatus>('/api/v1/network/status');
   */
  async get<T>(endpoint: string, init?: RequestInit): Promise<T> {
    const isAuthEndpoint: boolean = isPreSessionEndpoint(endpoint);
    const issuedGeneration = sessionGeneration;
    const makeRequest = (): Promise<Response> =>
      fetch(`${API_BASE}${endpoint}`, {
        ...init,
        method: 'GET',
        credentials: 'include', // Send httpOnly cookies
        headers: new Headers(init?.headers),
      });

    const response = await makeRequest();
    return handleResponse<T>(response, isAuthEndpoint, makeRequest, issuedGeneration);
  },

  /**
   * Performs a POST request with optional JSON body.
   * Automatically includes CSRF token for authenticated requests.
   *
   * @param endpoint - API endpoint path
   * @param body - Request body (will be JSON serialized)
   * @returns Promise resolving to typed response data
   * @example
   * const result = await api.post<Result>('/api/v1/network/scan', { subnet: '192.168.1.0/24' });
   */
  post<T>(endpoint: string, body?: unknown, init?: RequestInit): Promise<T> {
    return mutate<T>('POST', endpoint, body, init);
  },

  /**
   * Performs a PUT request with optional JSON body.
   * Automatically includes CSRF token for authenticated requests.
   *
   * @param endpoint - API endpoint path
   * @param body - Request body (will be JSON serialized)
   * @returns Promise resolving to typed response data
   * @example
   * await api.put('/api/v1/settings', { theme: 'dark' });
   */
  put<T>(endpoint: string, body?: unknown, init?: RequestInit): Promise<T> {
    return mutate<T>('PUT', endpoint, body, init);
  },

  /**
   * Performs a PATCH request with optional JSON body.
   * Automatically includes CSRF token for authenticated requests.
   *
   * @param endpoint - API endpoint path
   * @param body - Request body (will be JSON serialized)
   * @returns Promise resolving to typed response data
   * @example
   * await api.patch('/api/v1/settings', { theme: 'dark' });
   */
  patch<T>(endpoint: string, body?: unknown, init?: RequestInit): Promise<T> {
    return mutate<T>('PATCH', endpoint, body, init);
  },

  /**
   * Performs a DELETE request to the specified endpoint.
   * Automatically includes CSRF token for authenticated requests.
   *
   * @param endpoint - API endpoint path
   * @returns Promise resolving to typed response data
   * @example
   * await api.delete('/api/v1/devices/12345');
   */
  delete<T>(endpoint: string, init?: RequestInit): Promise<T> {
    return mutate<T>('DELETE', endpoint, undefined, init);
  },

  /**
   * Raw fetch method for cases requiring direct Response object access.
   * Automatically includes cookie credentials.
   *
   * @param endpoint - API endpoint path
   * @param init - Optional fetch configuration
   * @returns Promise resolving to Fetch API Response object
   */
  fetch(endpoint: string, init?: RequestInit): Promise<Response> {
    return fetch(`${API_BASE}${endpoint}`, {
      ...init,
      credentials: 'include', // Send httpOnly cookies
      headers: new Headers(init?.headers),
    });
  },
};
