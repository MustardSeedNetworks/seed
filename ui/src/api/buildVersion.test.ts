import { afterEach, describe, expect, it, vi } from 'vitest';
import { pingDaemon } from './buildVersion';

describe('pingDaemon', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('cancels the body it does not read, so no response is left in flight', async () => {
    const cancel = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, status: 200, body: { cancel } }));
    await pingDaemon(new AbortController().signal);
    expect(cancel).toHaveBeenCalledOnce();
  });

  it('rejects on a non-2xx answer', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({ ok: false, status: 503, body: { cancel: vi.fn() } }),
    );
    await expect(pingDaemon(new AbortController().signal)).rejects.toThrow('status 503');
  });
});
