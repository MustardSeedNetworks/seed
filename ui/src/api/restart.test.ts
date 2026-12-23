/**
 * Restarting Seed (D-SEED-126): the client resolves only once /__version
 * reports a different startedAt, including when the connection closes before
 * the 202 arrives, and passes a refusal straight back.
 */

import { SessionUndecidedError } from '@mustardseednetworks/auth-ui/refresh';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, beginSession, clearCSRFToken } from './client';
import { restartSeed } from './restart';

const version = (startedAt: string): Response =>
  new Response(JSON.stringify({ startedAt }), { status: 200 });

describe('restartSeed', () => {
  let versions: Array<() => Promise<Response>>;
  let restartAnswer: () => Promise<Response>;
  let refreshAnswer: () => Promise<Response>;

  beforeEach(() => {
    vi.useFakeTimers();
    clearCSRFToken();
    beginSession();
    versions = [];
    vi.spyOn(globalThis, 'fetch').mockImplementation((input: RequestInfo | URL) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.includes('/api/v1/auth/csrf')) {
        return Promise.resolve(new Response(JSON.stringify({ token: 'csrf-1' }), { status: 200 }));
      }
      if (url.includes('/api/v1/auth/refresh')) {
        return refreshAnswer();
      }
      if (url.includes('/api/v1/service/restart')) {
        return restartAnswer();
      }
      return (versions.shift() ?? (() => Promise.resolve(version('t1'))))();
    });
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it.each([
    [
      'the 202 arrives',
      () => Promise.resolve(new Response(JSON.stringify({ startedAt: 't0' }), { status: 202 })),
    ],
    ['the connection closes first', () => Promise.reject(new TypeError('Failed to fetch'))],
  ])('waits for a new startedAt when %s', async (_name, answer) => {
    restartAnswer = answer;
    versions = [
      () => Promise.resolve(version('t0')),
      () => Promise.reject(new TypeError('refused')),
      () => Promise.resolve(version('t0')),
      () => Promise.resolve(version('t1')),
    ];

    const restarted = restartSeed();
    await vi.runAllTimersAsync();
    await expect(restarted).resolves.toBeUndefined();
    expect(versions).toHaveLength(0);
  });

  it('passes a refusal back without waiting', async () => {
    restartAnswer = () =>
      Promise.resolve(
        new Response(
          JSON.stringify({ code: 'permission_denied', message: 'Administrators only.' }),
          { status: 403 },
        ),
      );
    versions = [() => Promise.resolve(version('t0'))];

    await expect(restartSeed()).rejects.toBeInstanceOf(ApiError);
  });

  it('does not wait for a restart Seed never accepted because the session was in doubt', async () => {
    restartAnswer = () => Promise.resolve(new Response('{}', { status: 401 }));
    refreshAnswer = () => Promise.resolve(new Response('{}', { status: 503 }));
    versions = [() => Promise.resolve(version('t0'))];

    await expect(restartSeed()).rejects.toBeInstanceOf(SessionUndecidedError);
  });
});
