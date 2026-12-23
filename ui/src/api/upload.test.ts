/**
 * api.upload sends a file over XMLHttpRequest for its progress, and keeps the
 * client's CSRF token and error handling.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, api, clearCSRFToken } from './client';

class FakeXhr {
  static last: FakeXhr;
  upload: {
    onprogress?: (e: { lengthComputable: boolean; loaded: number; total: number }) => void;
  } = {};
  onload?: () => void;
  onerror?: () => void;
  onabort?: () => void;
  onloadend?: () => void;
  withCredentials = false;
  status = 0;
  statusText = '';
  responseText = '';
  method = '';
  url = '';
  headers = new Headers();
  body: unknown;

  constructor() {
    FakeXhr.last = this;
  }
  open(method: string, url: string): void {
    this.method = method;
    this.url = url;
  }
  setRequestHeader(name: string, value: string): void {
    this.headers.set(name, value);
  }
  send(body: unknown): void {
    this.body = body;
  }
  abort(): void {
    this.onabort?.();
    this.onloadend?.();
  }
  answer(status: number, body: unknown): void {
    this.status = status;
    this.responseText = JSON.stringify(body);
    this.onload?.();
    this.onloadend?.();
  }
}

const file = new File(['image'], 'new.bin');

async function sending(): Promise<FakeXhr> {
  await vi.waitFor(() => expect(FakeXhr.last?.body).toBe(file));
  return FakeXhr.last;
}

describe('api.upload', () => {
  beforeEach(() => {
    clearCSRFToken();
    vi.stubGlobal('XMLHttpRequest', FakeXhr);
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(JSON.stringify({ token: 'csrf-1' }))),
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    Reflect.deleteProperty(FakeXhr, 'last');
  });

  it('sends the raw file with the CSRF token and reports progress', async () => {
    const onProgress = vi.fn();
    const done = api.upload<{ id: string }>('/api/v1/device-images?name=new.bin', {
      file,
      onProgress,
      signal: new AbortController().signal,
    });
    const xhr = await sending();
    expect([xhr.method, xhr.withCredentials]).toEqual(['POST', true]);
    expect(xhr.headers.get('X-CSRF-Token')).toBe('csrf-1');
    expect(xhr.headers.get('Content-Type')).toBe('application/octet-stream');

    xhr.upload.onprogress?.({ lengthComputable: true, loaded: 1, total: 4 });
    expect(onProgress).toHaveBeenCalledWith(0.25);

    xhr.answer(201, { id: 'dim-1' });
    await expect(done).resolves.toEqual({ id: 'dim-1' });
  });

  it("reports the server's refusal as an ApiError", async () => {
    const done = api.upload('/api/v1/device-images', {
      file,
      onProgress: vi.fn(),
      signal: new AbortController().signal,
    });
    (await sending()).answer(409, {
      error: { code: 'conflict', message: 'An image with this name already exists' },
    });
    await expect(done).rejects.toBeInstanceOf(ApiError);
  });

  it('stops when it is aborted', async () => {
    const controller = new AbortController();
    const done = api.upload('/api/v1/device-images', {
      file,
      onProgress: vi.fn(),
      signal: controller.signal,
    });
    await sending();
    controller.abort();
    await expect(done).rejects.toMatchObject({ name: 'AbortError' });
  });
});
