/**
 * Tests for the API client's session-expiry handling.
 *
 * The case that matters here is a 401 that arrives *late*: a request issued
 * under one session, whose response lands after the user has already logged in
 * again. Expiring the session on that response logs out the session that
 * replaced it — see #2204, where it reset the login form to
 * "Session expired. Please log in again." immediately after a successful login.
 */

import { SessionUndecidedError } from '@mustardseednetworks/auth-ui/refresh';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  ApiError,
  api,
  beginSession,
  clearCSRFToken,
  SessionExpiredError,
  setActionRefusedCallback,
  setSessionExpiredCallback,
} from './client';

/** A 401 with a failing refresh — the path that reaches onSessionExpired. */
function mockUnauthorizedWithFailedRefresh(): void {
  vi.spyOn(globalThis, 'fetch').mockImplementation((input: RequestInfo | URL) => {
    const url = typeof input === 'string' ? input : input.toString();
    // The refresh attempt fails the way the server reports an absent cookie.
    if (url.includes('/api/v1/auth/refresh')) {
      return Promise.resolve(new Response('{}', { status: 401 }));
    }
    return Promise.resolve(new Response('{}', { status: 401 }));
  });
}

describe('api client session expiry', () => {
  let onExpired: ReturnType<typeof vi.fn<() => void>>;

  beforeEach(() => {
    onExpired = vi.fn<() => void>();
    setSessionExpiredCallback(onExpired);
    clearCSRFToken();
    // These cases all model a client that IS signed in — the client refuses to
    // expire a session it never established (#2643), so say that it holds one.
    beginSession();
    mockUnauthorizedWithFailedRefresh();
  });

  afterEach(() => {
    setSessionExpiredCallback(null);
    vi.restoreAllMocks();
  });

  it('expires the session when the 401 belongs to the current session', async () => {
    await expect(api.get('/api/v1/status')).rejects.toThrow('Session expired');

    expect(onExpired).toHaveBeenCalledTimes(1);
  });

  it('does not expire a newer session when a stale 401 arrives after re-login', async () => {
    // The request is issued under the current session...
    const inFlight = api.get('/api/v1/status');

    // ...but the user logs in again before its 401 is handled.
    beginSession();

    await expect(inFlight).rejects.toThrow('Session expired');

    // The 401 belongs to the previous session. Acting on it would log out the
    // session that just replaced it.
    expect(onExpired).not.toHaveBeenCalled();
  });

  it.each([
    ['is rate-limited', 429],
    ['fails', 503],
    ['gets no answer', null],
  ])('keeps the session when the refresh %s', async (_, status) => {
    vi.mocked(globalThis.fetch).mockImplementation((input) => {
      if (!String(input).includes('/api/v1/auth/refresh')) {
        return Promise.resolve(new Response('{}', { status: 401 }));
      }
      return status === null
        ? Promise.reject(new TypeError('Failed to fetch'))
        : Promise.resolve(new Response('{}', { status }));
    });

    const err: unknown = await api.get('/api/v1/status').catch((e: unknown) => e);

    expect(err).toBeInstanceOf(SessionUndecidedError);
    expect(onExpired).not.toHaveBeenCalled();
  });
});

/**
 * Tests for the CSRF token a retry carries after a silent refresh.
 *
 * The refreshed access token is a different JWT, and the server keys CSRF
 * tokens by the bearer (`csrf.SessionKey`), so a retry that reuses the token
 * minted for the old bearer is answered 403. Treating that 403 as "session
 * expired" logged the operator out of a perfectly valid session — see #2633.
 */
describe('api client retry after refresh', () => {
  let onExpired: ReturnType<typeof vi.fn<() => void>>;
  /** Every settings attempt, in order, with the CSRF token it carried. */
  let attempts: (string | null)[];
  /** How many times a CSRF token was minted. */
  let csrfMints: number;

  /**
   * The server as it behaves for #2633: the first attempt is 401 (expired
   * access token), the refresh succeeds, and the retry is answered by
   * `retryStatus` — 403 when the retry reuses the stale CSRF token.
   *
   * Each `/auth/csrf` call mints a *distinct* token, so a test asserting the
   * retry carried a fresh one cannot pass by comparing one shared constant
   * against itself.
   */
  function mockRefreshThen(retryStatus: number, retryBody: string): void {
    vi.spyOn(globalThis, 'fetch').mockImplementation(
      (input: RequestInfo | URL, init?: RequestInit) => {
        const url = typeof input === 'string' ? input : input.toString();
        if (url.includes('/api/v1/auth/refresh')) {
          return Promise.resolve(new Response('{}', { status: 200 }));
        }
        if (url.includes('/api/v1/auth/csrf')) {
          csrfMints++;
          return Promise.resolve(
            new Response(JSON.stringify({ token: `csrf-${csrfMints}` }), { status: 200 }),
          );
        }
        attempts.push(new Headers(init?.headers).get('X-CSRF-Token'));
        return attempts.length === 1
          ? Promise.resolve(new Response('{}', { status: 401 }))
          : Promise.resolve(new Response(retryBody, { status: retryStatus }));
      },
    );
  }

  beforeEach(() => {
    onExpired = vi.fn<() => void>();
    setSessionExpiredCallback(onExpired);
    clearCSRFToken();
    // A signed-in client, as above (#2643).
    beginSession();
    attempts = [];
    csrfMints = 0;
  });

  afterEach(() => {
    setSessionExpiredCallback(null);
    vi.restoreAllMocks();
  });

  it('retries with a CSRF token minted after the refresh', async () => {
    mockRefreshThen(403, JSON.stringify({ message: 'Invalid CSRF token' }));

    // The error describes the retry's response, not the 401 that preceded it.
    await expect(api.post('/api/v1/settings', { theme: 'dark' })).rejects.toMatchObject({
      name: 'ApiError',
      status: 403,
      message: 'Invalid CSRF token',
    });

    // Two attempts, and the second carried a token minted after the refresh.
    expect(attempts).toEqual(['csrf-1', 'csrf-2']);
    expect(csrfMints).toBe(2);
    // A 403 on the retry is an ordinary request error, not a dead session.
    expect(onExpired).not.toHaveBeenCalled();
  });

  it('sends once more with a fresh token after another tab renewed the session', async () => {
    let live = 'csrf-1';
    vi.spyOn(globalThis, 'fetch').mockImplementation((input, init) => {
      if (String(input).includes('/api/v1/auth/csrf')) {
        csrfMints++;
        return Promise.resolve(Response.json({ token: live }));
      }
      const token = new Headers(init?.headers).get('X-CSRF-Token');
      attempts.push(token);
      return Promise.resolve(
        token === live
          ? Response.json({ saved: true })
          : Response.json(
              { code: 'permission_denied', message: 'Invalid CSRF token', field: 'X-Csrf-Token' },
              { status: 403 },
            ),
      );
    });
    await api.post('/api/v1/settings', {});

    live = 'csrf-2';
    await expect(api.post('/api/v1/settings', {})).resolves.toEqual({ saved: true });
    expect(attempts).toEqual(['csrf-1', 'csrf-1', 'csrf-2']);
    expect(csrfMints).toBe(2);
  });

  it('expires the session only when the retry is itself a 401', async () => {
    mockRefreshThen(401, '{}');

    await expect(api.post('/api/v1/settings', { theme: 'dark' })).rejects.toBeInstanceOf(
      SessionExpiredError,
    );

    expect(onExpired).toHaveBeenCalledTimes(1);
  });
});

/**
 * Every non-2xx answer other than an expired session is an `ApiError`, so a
 * caller branches on `status` and `code` rather than on the message (#763).
 */
describe('api client ApiError', () => {
  function respondWith(status: number, body: string, headers?: Record<string, string>): void {
    vi.spyOn(globalThis, 'fetch').mockImplementation((input: RequestInfo | URL) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.includes('/api/v1/auth/csrf')) {
        return Promise.resolve(new Response(JSON.stringify({ token: 'csrf-1' }), { status: 200 }));
      }
      return Promise.resolve(new Response(body, { status, headers }));
    });
  }

  async function rejection(request: () => Promise<unknown>): Promise<ApiError> {
    const err: unknown = await request().then(
      () => undefined,
      (e: unknown) => e,
    );
    expect(err).toBeInstanceOf(ApiError);
    return err as ApiError;
  }

  beforeEach(() => {
    clearCSRFToken();
    beginSession();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it.each([
    [400, 'invalid_input', 'CIDR overlaps an existing subnet.'],
    [403, 'permission_denied', 'Your role cannot change settings.'],
    [404, 'not_found', 'There is no profile with that ID.'],
    [409, 'conflict', 'A profile with that name already exists.'],
    [500, 'internal', 'The settings could not be saved.'],
  ])('carries status %i and the fleet error shape', async (status, code, message) => {
    const body = { code, message, hint: 'Do the next thing.', field: 'name', requestId: 'req-42' };
    respondWith(status, JSON.stringify(body), { 'X-Request-ID': 'req-42' });

    const err = await rejection(() => api.put('/api/v1/settings', {}));

    expect(err).toMatchObject({
      status,
      code,
      message,
      hint: 'Do the next thing.',
      field: 'name',
      requestId: 'req-42',
    });
    expect(err.body).toEqual(body);
  });

  it('reports a refused action, but not a refused read or another failure', async () => {
    const refused = vi.fn();
    setActionRefusedCallback(refused);
    try {
      const body = { code: 'precondition', message: 'This feature is not in your license.' };
      respondWith(422, JSON.stringify(body));
      await rejection(() => api.get('/api/v1/reports/schedules'));
      expect(refused).not.toHaveBeenCalled();
      await rejection(() => api.post('/api/v1/reports', {}));
      expect(refused).toHaveBeenCalledTimes(1);

      vi.restoreAllMocks();
      respondWith(500, '');
      await rejection(() => api.post('/api/v1/reports', {}));
      expect(refused).toHaveBeenCalledTimes(1);
    } finally {
      setActionRefusedCallback(null);
    }
  });

  it('turns a plain-text reply into a message naming the status, never a bare code', async () => {
    respondWith(502, 'Bad Gateway\n', { 'Content-Type': 'text/plain', 'X-Request-ID': 'req-7' });

    const err = await rejection(() => api.get('/api/v1/status'));

    expect(err).toMatchObject({ status: 502, code: 'unreachable', requestId: 'req-7' });
    expect(err.message).toContain('502');
    expect(err.hint).toContain('request_id=req-7');
    expect(err.body).toBeUndefined();
  });

  it('maps an unknown code to the closed set by status', async () => {
    respondWith(400, JSON.stringify({ code: 'NOT_A_FLEET_CODE', message: 'Bad thing.' }));

    const err = await rejection(() => api.get('/api/v1/status'));

    expect(err).toMatchObject({ status: 400, code: 'invalid_input', message: 'Bad thing.' });
  });

  it('reports an unauthenticated 401 as SessionExpiredError, not ApiError', async () => {
    respondWith(
      401,
      JSON.stringify({
        code: 'unauthenticated',
        message: 'You are not signed in.',
        requestId: 'r',
      }),
    );

    await expect(api.get('/api/v1/status')).rejects.toBeInstanceOf(SessionExpiredError);
  });
});

/**
 * `GET /auth/csrf` mints with roots' `Manager.Generate`, which replaces
 * the session's stored token, so a second concurrent mint invalidates the token
 * the first caller is holding. Two mutations that both 401 wake from the same
 * refresh and both need a token — the case the client has to fetch only once.
 */
describe('api client concurrent CSRF mint', () => {
  let csrfMints: number;
  /** The CSRF token each settings attempt carried, in completion order. */
  let attempts: (string | null)[];

  beforeEach(() => {
    clearCSRFToken();
    csrfMints = 0;
    attempts = [];
    const seen = new Map<string, number>();

    vi.spyOn(globalThis, 'fetch').mockImplementation(
      (input: RequestInfo | URL, init?: RequestInit) => {
        const url = typeof input === 'string' ? input : input.toString();
        if (url.includes('/api/v1/auth/refresh')) {
          return Promise.resolve(new Response('{}', { status: 200 }));
        }
        if (url.includes('/api/v1/auth/csrf')) {
          csrfMints++;
          return Promise.resolve(
            new Response(JSON.stringify({ token: `csrf-${csrfMints}` }), { status: 200 }),
          );
        }
        attempts.push(new Headers(init?.headers).get('X-CSRF-Token'));
        // Each endpoint's first attempt is the one whose access token expired.
        const n = (seen.get(url) ?? 0) + 1;
        seen.set(url, n);
        return Promise.resolve(new Response('{}', { status: n === 1 ? 401 : 200 }));
      },
    );
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('mints one token for two mutations retrying after the same refresh', async () => {
    await Promise.all([
      api.post('/api/v1/settings', { theme: 'dark' }),
      api.put('/api/v1/alerts/rules/1', { enabled: true }),
    ]);

    // One mint for the first attempts, one for the retries — not one per retry.
    expect(csrfMints).toBe(2);
    // Both retries carried the post-refresh token, so neither was invalidated
    // by the other's mint.
    expect(attempts.slice(2)).toEqual(['csrf-2', 'csrf-2']);
  });
});

/**
 * The CSRF header on authenticated `/api/v1/auth/` mutations.
 *
 * `mutate()` treats the whole `/api/v1/auth/` prefix as pre-session and sends
 * no CSRF token. Only the login half is pre-session: the server's
 * `isCSRFExemptPath` exempts `login`, `refresh`, `logout`, `login/totp` and
 * `webauthn/login/{begin,finish}` and nothing else, so the five *enrolment*
 * mutations below run under a live session and the server answers
 * `403 CSRF token required` (proved through the real chain in
 * `internal/api/mfa_csrf_chain_internal_test.go`). Enabling MFA from the
 * shipped UI therefore cannot succeed.
 */
describe('api client CSRF on authenticated auth mutations', () => {
  /** The CSRF token each non-`/auth/csrf` request carried, by URL. */
  let sent: Array<[string, string | null]>;

  beforeEach(() => {
    clearCSRFToken();
    beginSession();
    sent = [];
    vi.spyOn(globalThis, 'fetch').mockImplementation(
      (input: RequestInfo | URL, init?: RequestInit) => {
        const url = typeof input === 'string' ? input : input.toString();
        if (url.includes('/api/v1/auth/csrf')) {
          return Promise.resolve(
            new Response(JSON.stringify({ token: 'csrf-1' }), { status: 200 }),
          );
        }
        sent.push([url, new Headers(init?.headers).get('X-CSRF-Token')]);
        return Promise.resolve(new Response('{}', { status: 200 }));
      },
    );
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it.each([
    '/api/v1/auth/totp/setup',
    '/api/v1/auth/totp/verify',
    '/api/v1/auth/totp/disable',
    '/api/v1/auth/webauthn/register/begin',
    '/api/v1/auth/webauthn/register/finish',
  ])('sends a CSRF token with POST %s', async (endpoint) => {
    await api.post(endpoint, {});

    expect(sent).toEqual([[expect.stringContaining(endpoint), 'csrf-1']]);
  });

  it.each([
    '/api/v1/auth/login',
    '/api/v1/auth/logout',
    '/api/v1/auth/login/totp',
    '/api/v1/auth/webauthn/login/begin',
    '/api/v1/auth/webauthn/login/finish',
  ])('sends no CSRF token with the pre-session POST %s', async (endpoint) => {
    await api.post(endpoint, {});

    expect(sent).toEqual([[expect.stringContaining(endpoint), null]]);
  });
});

/**
 * A successful DELETE answers 204 with no body. Parsing it as JSON threw after
 * the delete had happened, so every delete reported a failure.
 */
describe('api client 204 No Content', () => {
  beforeEach(() => {
    clearCSRFToken();
    beginSession();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('resolves a bodiless 204 instead of failing to parse it', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation((input: RequestInfo | URL) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.includes('/api/v1/auth/csrf')) {
        return Promise.resolve(new Response(JSON.stringify({ token: 'csrf-1' }), { status: 200 }));
      }
      return Promise.resolve(new Response(null, { status: 204 }));
    });

    await expect(api.delete('/api/v1/report-schedules/s1')).resolves.toBeUndefined();
  });
});
