/**
 * The session store: what ends a session, and what must not be shown as one
 * ending.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api, setSessionExpiredCallback } from '../api';
import { useAuthStore } from './authStore';

const calls: string[] = [];
let answer: (path: string) => Response;

beforeEach(() => {
  calls.length = 0;
  useAuthStore.setState({ isAuthenticated: false, notice: null, ssoError: null });
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
    const path = String(input);
    calls.push(path);
    return answer(path);
  });
});

afterEach(() => {
  setSessionExpiredCallback(null);
  vi.restoreAllMocks();
});

const status = (code: number): Response => new Response('{}', { status: code });

describe('sign-out', () => {
  beforeEach(() => useAuthStore.getState().markSignedIn());

  it('ends the session once the server confirmed it', async () => {
    answer = () => status(200);
    expect(await useAuthStore.getState().logout()).toBe(true);
    expect(useAuthStore.getState()).toMatchObject({ isAuthenticated: false, notice: null });
    expect(calls).toEqual(['/api/v1/auth/logout']);
  });

  it('refreshes and retries once when the access token had lapsed', async () => {
    let attempts = 0;
    answer = (path) => {
      if (path.endsWith('/logout')) {
        attempts++;
        return status(attempts === 1 ? 401 : 200);
      }
      return status(200);
    };
    expect(await useAuthStore.getState().logout()).toBe(true);
    expect(calls).toEqual(['/api/v1/auth/logout', '/api/v1/auth/refresh', '/api/v1/auth/logout']);
  });

  it.each([
    ['the server refuses', () => status(500)],
    ['neither token is accepted', () => status(401)],
    [
      'the server cannot be reached',
      () => {
        throw new TypeError('Failed to fetch');
      },
    ],
  ])('keeps the session when %s', async (_, refusal) => {
    answer = refusal;
    expect(await useAuthStore.getState().logout()).toBe(false);
    expect(useAuthStore.getState().isAuthenticated).toBe(true);
  });
});

describe('expiry', () => {
  it('says the session expired when a live one goes stale', async () => {
    answer = () => status(401);
    useAuthStore.getState().markSignedIn();
    setSessionExpiredCallback(() => useAuthStore.getState().expireSession());
    await expect(api.get('/api/v1/profiles')).rejects.toThrow('Session expired');
    expect(useAuthStore.getState()).toMatchObject({
      isAuthenticated: false,
      notice: 'Your session expired. Sign in again.',
    });
  });

  it('says nothing after a sign-out', async () => {
    useAuthStore.getState().markSignedIn();
    answer = () => status(200);
    await useAuthStore.getState().logout();
    useAuthStore.getState().expireSession();
    expect(useAuthStore.getState().notice).toBeNull();
  });
});

it('reads a single sign-on refusal once and takes it out of the address', async () => {
  window.history.replaceState(null, '', '/?sso_error=No%20access.');
  vi.resetModules();
  const { useAuthStore: fresh } = await import('./authStore');
  expect(fresh.getState().ssoError).toBe('No access.');
  expect(window.location.search).toBe('');
  fresh.getState().clearMessages();
  expect(fresh.getState().ssoError).toBeNull();
});
