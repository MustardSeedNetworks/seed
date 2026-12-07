// biome-ignore-all lint/nursery/useAwaitThenable: act() returns Promise when given async callback
// biome-ignore-all lint/suspicious/useAwait: async callbacks in act() are required for React Testing Library even without await
/**
 * useAuth.test.ts - Authentication Hook Tests
 *
 * Purpose: Test suite for the useAuth hook with cookie-based authentication.
 * Tests authentication state management, cookie handling, and session management.
 *
 * Key Test Areas:
 * - Cookie-based authentication (httpOnly cookies set by backend)
 * - Session restoration via API call on mount
 * - Login/logout flow with cookies
 * - Token returned for WebSocket connections only
 * - Legacy localStorage cleanup
 *
 * Test Framework: Vitest with React Testing Library hooks
 * Mocks: localStorage, fetch API
 *
 * Usage:
 * ```bash
 * npm test -- useAuth.test.ts
 * ```
 *
 * Dependencies: vitest, @testing-library/react
 */

import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { LoginOutcome } from './useAuth';
import { useAuth } from './useAuth';

/* Inferred rather than annotated. `ReturnType<typeof vi.fn>` is
   `Mock<Constructable | Procedure>`, which is not callable with arguments, so
   the annotation made every `mockLocalStorage.setItem('k', 'v')` below a type
   error — invisible while test files were outside the typecheck graph (#1946).
   Inference gives each member its real signature. */
const mockLocalStorage = (() => {
  let store: Record<string, string> = {};
  return {
    getItem: vi.fn((key: string) => store[key] || null),
    setItem: vi.fn((key: string, value: string) => {
      store[key] = value;
    }),
    removeItem: vi.fn((key: string) => {
      delete store[key];
    }),
    clear: (): void => {
      store = {};
    },
  };
})();

Object.defineProperty(window, 'localStorage', {
  value: mockLocalStorage,
});

// Mock fetch. The cast belongs on the assignment, not the binding: annotating
// the binding hides vi.fn()'s mock methods from every call site below.
const mockFetch = vi.fn();

/** A real non-2xx Response carrying the server's {code, message, hint, requestId} body. */
function jsonFailure(status: number, body: Record<string, unknown>): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}
global.fetch = mockFetch as unknown as typeof fetch;

describe('useAuth', () => {
  beforeEach(() => {
    mockLocalStorage.clear();
    vi.clearAllMocks();
  });

  it('starts with loading state and checks auth status', async () => {
    // Mock /api/v1/status to return 401 (not authenticated)
    mockFetch.mockResolvedValueOnce({
      ok: false,
      status: 401,
    });

    const { result } = renderHook(() => useAuth());

    // Should start loading
    expect(result.current.isLoading).toBe(true);

    // Wait for status check to complete
    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    expect(result.current.isAuthenticated).toBe(false);
    expect(result.current.token).toBeNull();
    expect(result.current.username).toBeNull();
  });

  it('restores auth state when backend confirms session', async () => {
    // Mock /api/v1/status to return 200 (authenticated)
    mockFetch.mockResolvedValueOnce({
      ok: true,
      status: 200,
    });

    const { result } = renderHook(() => useAuth());

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    expect(result.current.isAuthenticated).toBe(true);
    expect(mockFetch).toHaveBeenCalledWith(
      '/api/v1/status',
      expect.objectContaining({ credentials: 'include' }),
    );
  });

  it('clears legacy localStorage keys on mount', async () => {
    // Set legacy keys (migrated to httpOnly cookies)
    mockLocalStorage.setItem('seed-token', 'old-token');
    mockLocalStorage.setItem('seed-token-expiry', '123456');
    mockLocalStorage.setItem('seed-username', 'olduser');

    mockFetch.mockResolvedValueOnce({ ok: false });

    renderHook(() => useAuth());

    await waitFor(() => {
      expect(mockLocalStorage.removeItem).toHaveBeenCalledWith('seed-token');
      expect(mockLocalStorage.removeItem).toHaveBeenCalledWith('seed-token-expiry');
      expect(mockLocalStorage.removeItem).toHaveBeenCalledWith('seed-username');
    });
  });

  it('login sets authenticated state on success', async () => {
    // Mock initial status check
    mockFetch.mockResolvedValueOnce({ ok: false });

    const { result } = renderHook(() => useAuth());

    await waitFor(() => expect(result.current.isLoading).toBe(false));

    // Mock successful login
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: () => Promise.resolve({ token: 'access-token', expires: 3600 }),
    });

    let loginResult = false;
    await act(async () => {
      loginResult = (await result.current.login('admin', 'password')).status === 'ok';
    });

    expect(loginResult).toBe(true);
    expect(result.current.isAuthenticated).toBe(true);
    expect(result.current.token).toBe('access-token'); // For WebSocket
    expect(result.current.username).toBe('admin');
    expect(mockFetch).toHaveBeenLastCalledWith(
      '/api/v1/auth/login',
      expect.objectContaining({
        method: 'POST',
        credentials: 'include',
        body: JSON.stringify({ username: 'admin', password: 'password' }),
      }),
    );
  });

  it('a late mount /status probe does not clobber a completed login (seed#1593)', async () => {
    // The mount-time /status probe is fired while unauthenticated. Hold it
    // pending, log in successfully, THEN let the stale 401 resolve — it must
    // not flip isAuthenticated back to false (the rotating E2E flake's cause).
    let resolveProbe!: (value: { ok: boolean; status: number }) => void;
    const pendingProbe = new Promise<{ ok: boolean; status: number }>((res) => {
      resolveProbe = res;
    });
    mockFetch.mockReturnValueOnce(pendingProbe); // mount /status — stays in flight

    const { result } = renderHook(() => useAuth());

    // Log in successfully while the mount probe is still pending.
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: () => Promise.resolve({ token: 'access-token', expires: 3600 }),
    });
    await act(async () => {
      await result.current.login('admin', 'password');
    });
    expect(result.current.isAuthenticated).toBe(true);

    // Now the stale mount probe resolves 401 — the guard must hold.
    await act(async () => {
      resolveProbe({ ok: false, status: 401 });
      await pendingProbe;
    });
    expect(result.current.isAuthenticated).toBe(true);
  });

  it('a mount /status probe resolving mid-login does not re-enable the form (seed#2256)', async () => {
    // The probe's own `finally` clears isLoading unconditionally. When a login
    // started first, that clears the LOGIN's loading flag: the submit button
    // re-enables and the spinner stops while the request is still in flight.
    // loginSupersededProbeRef already guards the probe's state updates; the
    // finally was left outside it.
    let resolveProbe!: (value: { ok: boolean; status: number }) => void;
    const pendingProbe = new Promise<{ ok: boolean; status: number }>((res) => {
      resolveProbe = res;
    });
    mockFetch.mockReturnValueOnce(pendingProbe); // mount /status — stays in flight

    const { result } = renderHook(() => useAuth());

    // Start a login that stays in flight for the rest of the test.
    let resolveLogin!: (value: unknown) => void;
    mockFetch.mockReturnValueOnce(
      new Promise((res) => {
        resolveLogin = res;
      }),
    );
    let loginCall!: Promise<LoginOutcome>;
    act(() => {
      loginCall = result.current.login('admin', 'password');
    });
    expect(result.current.isLoading).toBe(true);

    // The stale mount probe now resolves. It must not clear the login's flag.
    await act(async () => {
      resolveProbe({ ok: false, status: 401 });
      await pendingProbe;
    });
    expect(result.current.isLoading).toBe(true);

    // Let the login finish, so the flag is cleared by its owner and the hook
    // is not left mid-flight.
    await act(async () => {
      resolveLogin({
        ok: true,
        json: () => Promise.resolve({ token: 'access-token', expires: 3600 }),
      });
      await loginCall;
    });
    expect(result.current.isLoading).toBe(false);
  });

  it('login sets error on failure', async () => {
    mockFetch.mockResolvedValueOnce({ ok: false }); // Initial status check

    const { result } = renderHook(() => useAuth());

    await waitFor(() => expect(result.current.isLoading).toBe(false));

    mockFetch.mockResolvedValueOnce(
      jsonFailure(401, {
        code: 'unauthenticated',
        message: 'The username or password is wrong.',
        hint: 'Check both and try again.',
        requestId: 'req-1',
      }),
    );

    let outcome: LoginOutcome | undefined;
    await act(async () => {
      outcome = await result.current.login('admin', 'wrongpassword');
    });

    expect(result.current.isAuthenticated).toBe(false);
    expect(outcome).toMatchObject({
      status: 'error',
      reason: 'invalid-credentials',
      error: { message: 'The username or password is wrong.', requestId: 'req-1' },
    });
  });

  it.each([
    [429, 'rate_limited', 'rate-limited'],
    [500, 'internal', 'unavailable'],
    [503, 'unavailable', 'unavailable'],
  ] as const)('login maps a %i (%s) to the %s reason', async (status, code, reason) => {
    mockFetch.mockResolvedValueOnce({ ok: false }); // Initial status check
    const { result } = renderHook(() => useAuth());
    await waitFor(() => expect(result.current.isLoading).toBe(false));

    mockFetch.mockResolvedValueOnce(
      jsonFailure(status, { code, message: 'M', hint: 'Try again in 5 minutes.', requestId: 'R' }),
    );
    let outcome: LoginOutcome | undefined;
    await act(async () => {
      outcome = await result.current.login('admin', 'pw');
    });

    expect(outcome).toMatchObject({
      status: 'error',
      reason,
      error: { message: 'M', hint: 'Try again in 5 minutes.', requestId: 'R' },
    });
  });

  it('login reads a proxy HTML 502 as unavailable, not as bad credentials', async () => {
    mockFetch.mockResolvedValueOnce({ ok: false }); // Initial status check
    const { result } = renderHook(() => useAuth());
    await waitFor(() => expect(result.current.isLoading).toBe(false));

    mockFetch.mockResolvedValueOnce(
      new Response('<html>Bad Gateway</html>', { status: 502, statusText: 'Bad Gateway' }),
    );
    let outcome: LoginOutcome | undefined;
    await act(async () => {
      outcome = await result.current.login('admin', 'pw');
    });

    expect(outcome).toMatchObject({ status: 'error', reason: 'unavailable' });
  });

  it('login handles network error', async () => {
    mockFetch.mockResolvedValueOnce({ ok: false }); // Initial status check

    const { result } = renderHook(() => useAuth());

    await waitFor(() => expect(result.current.isLoading).toBe(false));

    mockFetch.mockRejectedValueOnce(new TypeError('Failed to fetch'));

    let outcome: LoginOutcome | undefined;
    await act(async () => {
      outcome = await result.current.login('admin', 'password');
    });

    expect(outcome).toMatchObject({ status: 'error', reason: 'unavailable' });
  });

  it('login sets isLoading during request', async () => {
    mockFetch.mockResolvedValueOnce({ ok: false }); // Initial status check

    const { result } = renderHook(() => useAuth());

    await waitFor(() => expect(result.current.isLoading).toBe(false));

    // Mock login that takes time
    let resolveLogin:
      | ((value: { ok: boolean; json: () => Promise<{ token: string; expires: number }> }) => void)
      | undefined;
    const loginPromise = new Promise<{
      ok: boolean;
      json: () => Promise<{ token: string; expires: number }>;
    }>((resolve) => {
      resolveLogin = resolve;
    });
    mockFetch.mockReturnValueOnce(loginPromise);

    act(() => {
      // Deliberately not awaited: the assertion below is about the state
      // while the login is still in flight.
      void result.current.login('admin', 'password');
    });

    // Should be loading
    expect(result.current.isLoading).toBe(true);

    // Resolve login
    if (resolveLogin) {
      resolveLogin({
        ok: true,
        json: () => Promise.resolve({ token: 'token', expires: 3600 }),
      });
    }

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });
  });

  it('logout clears auth state', async () => {
    // Mock initial authenticated state
    mockFetch.mockResolvedValueOnce({ ok: true });

    const { result } = renderHook(() => useAuth());

    await waitFor(() => {
      expect(result.current.isAuthenticated).toBe(true);
    });

    // Mock logout endpoint
    mockFetch.mockResolvedValueOnce({ ok: true });

    await act(async () => {
      await result.current.logout();
    });

    expect(result.current.isAuthenticated).toBe(false);
    expect(result.current.token).toBeNull();
    expect(result.current.username).toBeNull();
  });

  it('logout calls backend endpoint', async () => {
    mockFetch.mockResolvedValueOnce({ ok: true }); // Initial status

    const { result } = renderHook(() => useAuth());

    await waitFor(() => expect(result.current.isAuthenticated).toBe(true));

    mockFetch.mockResolvedValueOnce({ ok: true });

    await act(async () => {
      await result.current.logout();
    });

    // Should have called logout endpoint with credentials
    await waitFor(() => {
      expect(mockFetch).toHaveBeenCalledWith(
        '/api/v1/auth/logout',
        expect.objectContaining({
          method: 'POST',
          credentials: 'include',
        }),
      );
    });
  });

  it('logout that cannot reach the server keeps the session and warns', async () => {
    mockFetch.mockResolvedValueOnce({ ok: true });
    const { result } = renderHook(() => useAuth());
    await waitFor(() => expect(result.current.isAuthenticated).toBe(true));

    mockFetch.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    await act(async () => {
      await result.current.logout();
    });

    expect(result.current.isAuthenticated).toBe(true);
    expect(result.current.logoutFailed).toBe(true);
  });

  it('logout refreshes and retries once after a 401', async () => {
    mockFetch.mockResolvedValueOnce({ ok: true });
    const { result } = renderHook(() => useAuth());
    await waitFor(() => expect(result.current.isAuthenticated).toBe(true));

    mockFetch
      .mockResolvedValueOnce({ ok: false, status: 401 }) // logout
      .mockResolvedValueOnce({ ok: true, status: 200 }) // refresh
      .mockResolvedValueOnce({ ok: true, status: 200 }); // logout retry
    await act(async () => {
      await result.current.logout();
    });

    const paths = mockFetch.mock.calls.slice(-3).map((c) => c[0]);
    expect(paths).toEqual(['/api/v1/auth/logout', '/api/v1/auth/refresh', '/api/v1/auth/logout']);
    expect(result.current.isAuthenticated).toBe(false);
    expect(result.current.logoutFailed).toBe(false);
  });

  it('logout still refused after the retry keeps the session and warns', async () => {
    mockFetch.mockResolvedValueOnce({ ok: true });
    const { result } = renderHook(() => useAuth());
    await waitFor(() => expect(result.current.isAuthenticated).toBe(true));

    mockFetch
      .mockResolvedValueOnce({ ok: false, status: 401 })
      .mockResolvedValueOnce({ ok: false, status: 401 })
      .mockResolvedValueOnce({ ok: false, status: 401 });
    await act(async () => {
      await result.current.logout();
    });

    expect(result.current.isAuthenticated).toBe(true);
    expect(result.current.logoutFailed).toBe(true);
  });

  describe('login request timeout', () => {
    it('sends an abort signal with the login request', async () => {
      mockFetch.mockResolvedValueOnce({ ok: false });
      const { result } = renderHook(() => useAuth());
      await waitFor(() => expect(result.current.isLoading).toBe(false));

      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve({ token: 'access-token', expires: 3600 }),
      });

      await act(async () => {
        await result.current.login('admin', 'password');
      });

      // Without a signal a server that accepts the connection and never answers
      // leaves the promise pending forever.
      const init = mockFetch.mock.calls.at(-1)?.[1] as RequestInit;
      expect(init.signal).toBeInstanceOf(AbortSignal);
    });

    it('re-enables the form when the request fails', async () => {
      mockFetch.mockResolvedValueOnce({ ok: false });
      const { result } = renderHook(() => useAuth());
      await waitFor(() => expect(result.current.isLoading).toBe(false));

      mockFetch.mockRejectedValueOnce(new TypeError('Failed to fetch'));

      let loginResult = true;
      await act(async () => {
        loginResult = (await result.current.login('admin', 'password')).status === 'ok';
      });

      expect(loginResult).toBe(false);
      // isLoading returning to false is what re-enables the submit button; a
      // form the operator cannot retry is the defect this guards.
      expect(result.current.isLoading).toBe(false);
      expect(result.current.isAuthenticated).toBe(false);
    });

    // The deadline copy is NOT asserted here. It used to be, by hand-building
    // an Error named TimeoutError -- a shape neither engine actually produces
    // for an aborted fetch (Chromium raises TimeoutError, WebKit AbortError),
    // so the test agreed with an implementation that was wrong on Safari and
    // shipped it. Whether a real deadline produces the operator-facing message
    // is asserted in e2e/error-scenarios.spec.ts against both engines, where
    // the abort is real.

    it('still reports an ordinary failure in its own words', async () => {
      mockFetch.mockResolvedValueOnce({ ok: false });
      const { result } = renderHook(() => useAuth());
      await waitFor(() => expect(result.current.isLoading).toBe(false));

      mockFetch.mockResolvedValueOnce(
        jsonFailure(401, { code: 'unauthenticated', message: 'Wrong.' }),
      );

      let outcome: LoginOutcome | undefined;
      await act(async () => {
        outcome = await result.current.login('admin', 'wrong');
      });

      expect(outcome).toMatchObject({ status: 'error', error: { message: 'Wrong.' } });
    });
  });
});
