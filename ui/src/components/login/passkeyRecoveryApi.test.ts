import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  beginPasskeyRecovery,
  completePasskeyRecovery,
  finishPasskeyRecovery,
} from './passkeyRecoveryApi';

function stubFetch(status: number, body: unknown): ReturnType<typeof vi.fn> {
  const fetchMock = vi.fn(() =>
    Promise.resolve(
      new Response(status === 204 ? null : JSON.stringify(body), {
        status,
        headers: { 'Content-Type': 'application/json' },
      }),
    ),
  );
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

const signal = new AbortController().signal;

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('passkey recovery transport', () => {
  it('posts each step to its recovery route with no CSRF header', async () => {
    const fetchMock = stubFetch(200, { publicKey: { challenge: 'c' } });
    await expect(beginPasskeyRecovery(signal)).resolves.toEqual({ challenge: 'c' });
    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe('/api/v1/recovery/passkey/begin');
    expect(init.method).toBe('POST');
    expect(init.headers).toEqual({ 'Content-Type': 'application/json' });
  });

  it('returns the grant finish answers', async () => {
    const grant = { grant: 'g', expiresAt: '2999-01-01T00:00:00Z' };
    stubFetch(200, grant);
    const credential = { id: 'cred' } as unknown as AuthenticationResponseJSON;
    await expect(finishPasskeyRecovery(credential, signal)).resolves.toEqual(grant);
  });

  it('refuses a finish answer that is not a grant', async () => {
    stubFetch(200, { grant: '' });
    const credential = { id: 'cred' } as unknown as AuthenticationResponseJSON;
    await expect(finishPasskeyRecovery(credential, signal)).rejects.toThrow('not a grant');
  });

  it('rejects a refused step with the daemon error code', async () => {
    stubFetch(401, {
      error: { code: 'unauthenticated', message: 'That passkey belongs to no account here.' },
    });
    const credential = { id: 'cred' } as unknown as AuthenticationResponseJSON;
    await expect(finishPasskeyRecovery(credential, signal)).rejects.toMatchObject({
      code: 'unauthenticated',
    });
  });

  it('completes with no body to read', async () => {
    const fetchMock = stubFetch(204, null);
    await expect(
      completePasskeyRecovery({ grant: 'g', password: 'p' }, signal),
    ).resolves.toBeUndefined();
    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe('/api/v1/recovery/passkey/complete');
    expect(JSON.parse(String(init.body))).toEqual({ grant: 'g', password: 'p' });
  });
});
