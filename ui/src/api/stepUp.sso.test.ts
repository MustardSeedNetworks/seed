/**
 * The identity-provider step-up (stepup_sso.go): the sign-in window goes to
 * the provider's address, a pending answer (409) is asked again, and the
 * token comes back once the server has the provider's confirmation.
 */

import { afterEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from './client';
import { confirmWithIdentityProvider, SSO_STEP_UP_POLL_MS } from './stepUp';

const post = vi.fn<(path: string, body: unknown) => Promise<unknown>>();
vi.mock('./client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./client')>();
  return { ...actual, api: { post: (path: string, body: unknown) => post(path, body) } };
});

const pending = (): ApiError =>
  new ApiError(
    409,
    { code: 'conflict', message: 'Your identity provider has not confirmed you yet.' },
    null,
  );

describe('confirmWithIdentityProvider', () => {
  afterEach(() => {
    post.mockReset();
    vi.useRealTimers();
  });

  it('asks again while the provider has not answered, then returns the token', async () => {
    vi.useFakeTimers();
    post.mockImplementation((path: string) => {
      if (path === '/api/v1/auth/step-up/sso') {
        return Promise.resolve({
          authUrl: 'https://idp.example.test/authorize?prompt=login',
          state: 's1',
          claimSecret: 'secret-1',
        });
      }
      return post.mock.calls.length < 3
        ? Promise.reject(pending())
        : Promise.resolve({ token: 'grant-sso', expiresAt: '2026-12-15T00:05:00Z' });
    });
    const popup = { location: { href: '' }, closed: false } as unknown as Window;

    const result = confirmWithIdentityProvider(popup, new AbortController().signal, vi.fn());
    await vi.advanceTimersByTimeAsync(SSO_STEP_UP_POLL_MS * 3);

    await expect(result).resolves.toMatchObject({ token: 'grant-sso' });
    expect(popup.location.href).toBe('https://idp.example.test/authorize?prompt=login');
    expect(post).toHaveBeenCalledWith('/api/v1/auth/step-up/sso/claim', {
      state: 's1',
      claimSecret: 'secret-1',
    });
  });

  it('stops on a refusal other than pending', async () => {
    vi.useFakeTimers();
    post.mockImplementation((path: string) =>
      path === '/api/v1/auth/step-up/sso'
        ? Promise.resolve({
            authUrl: 'https://idp.example.test/authorize',
            state: 's1',
            claimSecret: 'secret-1',
          })
        : Promise.reject(
            new ApiError(403, { code: 'permission_denied', message: 'Not confirmed.' }, null),
          ),
    );
    const popup = { location: { href: '' }, closed: false } as unknown as Window;

    const result = confirmWithIdentityProvider(popup, new AbortController().signal, vi.fn());
    const settled = expect(result).rejects.toMatchObject({ status: 403 });
    await vi.advanceTimersByTimeAsync(SSO_STEP_UP_POLL_MS);
    await settled;
  });

  it('reports a closed window once and keeps asking, so a late answer still lands', async () => {
    vi.useFakeTimers();
    let claims = 0;
    post.mockImplementation((path: string) => {
      if (path === '/api/v1/auth/step-up/sso') {
        return Promise.resolve({
          authUrl: 'https://idp.example.test/authorize',
          state: 's1',
          claimSecret: 'secret-1',
        });
      }
      claims += 1;
      return claims < 3
        ? Promise.reject(pending())
        : Promise.resolve({ token: 'grant-sso', expiresAt: '2026-12-15T00:05:00Z' });
    });
    const popup = { location: { href: '' }, closed: true } as unknown as Window;
    const onClosed = vi.fn();

    const result = confirmWithIdentityProvider(popup, new AbortController().signal, onClosed);
    await vi.advanceTimersByTimeAsync(SSO_STEP_UP_POLL_MS * 3);

    await expect(result).resolves.toMatchObject({ token: 'grant-sso' });
    expect(onClosed).toHaveBeenCalledOnce();
  });

  it('waits out a rate limit instead of failing', async () => {
    vi.useFakeTimers();
    let claims = 0;
    post.mockImplementation((path: string) => {
      if (path === '/api/v1/auth/step-up/sso') {
        return Promise.resolve({
          authUrl: 'https://idp.example.test/authorize',
          state: 's1',
          claimSecret: 'secret-1',
        });
      }
      claims += 1;
      return claims === 1
        ? Promise.reject(
            new ApiError(
              429,
              { code: 'rate_limited', message: 'Slow down.', retryAfter: 10 },
              null,
            ),
          )
        : Promise.resolve({ token: 'grant-sso', expiresAt: '2026-12-15T00:05:00Z' });
    });
    const popup = { location: { href: '' }, closed: false } as unknown as Window;

    const result = confirmWithIdentityProvider(popup, new AbortController().signal, vi.fn());
    await vi.advanceTimersByTimeAsync(SSO_STEP_UP_POLL_MS + 5000);
    expect(claims).toBe(1);
    await vi.advanceTimersByTimeAsync(10_000);

    await expect(result).resolves.toMatchObject({ token: 'grant-sso' });
  });
});
