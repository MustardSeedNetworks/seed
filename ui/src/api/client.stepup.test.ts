/**
 * A host action the server refuses for want of a password step-up
 * (D-SEED-124): the client asks the registered prompt once, then resends the
 * same request carrying the token.
 */

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  ApiError,
  api,
  beginSession,
  clearCSRFToken,
  STEP_UP_HEADER,
  setStepUpPrompt,
} from './client';

const refusal = (field: string): Response =>
  new Response(
    JSON.stringify({ code: 'permission_denied', message: 'Re-enter your password.', field }),
    {
      status: 403,
    },
  );

describe('api client step-up', () => {
  /** The step-up header each request to the action carried. */
  let sent: Array<string | null>;
  let answers: Response[];

  beforeEach(() => {
    clearCSRFToken();
    beginSession();
    sent = [];
    answers = [];
    vi.spyOn(globalThis, 'fetch').mockImplementation(
      (input: RequestInfo | URL, init?: RequestInit) => {
        const url = typeof input === 'string' ? input : input.toString();
        if (url.includes('/api/v1/auth/csrf')) {
          return Promise.resolve(
            new Response(JSON.stringify({ token: 'csrf-1' }), { status: 200 }),
          );
        }
        sent.push(new Headers(init?.headers).get(STEP_UP_HEADER));
        return Promise.resolve(answers.shift() ?? new Response('{}', { status: 200 }));
      },
    );
  });

  afterEach(() => {
    setStepUpPrompt(null);
    vi.restoreAllMocks();
  });

  it('asks once and resends the action with the token', async () => {
    const prompt = vi.fn(() => Promise.resolve('grant-1'));
    setStepUpPrompt(prompt);
    answers = [
      refusal(STEP_UP_HEADER),
      new Response(JSON.stringify({ ok: true }), { status: 200 }),
    ];

    await expect(api.post('/api/v1/network/mtu', { mtu: 1400 })).resolves.toEqual({ ok: true });

    expect(prompt).toHaveBeenCalledTimes(1);
    expect(sent).toEqual([null, 'grant-1']);
  });

  it.each([
    ['the prompt is cancelled', () => Promise.resolve(null), [null]],
    ['no prompt is registered', null, [null]],
  ] as const)('surfaces the refusal when %s', async (_name, prompt, wantSent) => {
    setStepUpPrompt(prompt);
    answers = [refusal(STEP_UP_HEADER)];

    const err = await api.post('/api/v1/network/mtu', {}).catch((e: unknown) => e);

    expect(err).toBeInstanceOf(ApiError);
    expect(sent).toEqual(wantSent);
  });

  it('does not prompt for a refusal on another field', async () => {
    const prompt = vi.fn(() => Promise.resolve('grant-1'));
    setStepUpPrompt(prompt);
    answers = [refusal('password')];

    await expect(api.post('/api/v1/auth/step-up', { password: 'x' })).rejects.toBeInstanceOf(
      ApiError,
    );

    expect(prompt).not.toHaveBeenCalled();
  });

  it('asks only once when the retried action is refused again', async () => {
    const prompt = vi.fn(() => Promise.resolve('grant-1'));
    setStepUpPrompt(prompt);
    answers = [refusal(STEP_UP_HEADER), refusal(STEP_UP_HEADER)];

    await expect(api.post('/api/v1/network/mtu', {})).rejects.toBeInstanceOf(ApiError);

    expect(prompt).toHaveBeenCalledTimes(1);
    expect(sent).toEqual([null, 'grant-1']);
  });
});
