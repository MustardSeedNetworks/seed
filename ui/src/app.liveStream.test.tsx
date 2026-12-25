/**
 * The live event stream is a Pro feature (`live_telemetry`). A Free or Starter
 * install must not open it: the daemon answers 422, EventSource gives up, and
 * the shell used to read that as a failing part, with a Reconnect button that
 * could never work (#4149). Without the stream the rail reports the daemon.
 */
import { renderSettled } from '@mustardseednetworks/ui-shared/test/renderSettled';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './app';
import './app/AppShell';
import { ProfileProvider } from './contexts/profileContext';
import './pages/LinkPage';
import './test/queriesSettleInAct';

const opened: string[] = [];

class RecordingEventSource {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 2;
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onmessage: (() => void) | null = null;
  readyState = 0;
  constructor(url: string) {
    opened.push(url);
  }
  close(): void {}
  addEventListener(): void {}
  removeEventListener(): void {}
}

const mockFetch = vi.fn();

function respond(features: string[]) {
  return (url: string): Promise<unknown> => {
    if (url.includes('/__version')) {
      return Promise.resolve({ ok: true, json: () => Promise.resolve({}) });
    }
    if (url.includes('/api/v1/setup/status')) {
      return Promise.resolve({
        ok: true,
        json: () => Promise.resolve({ needsSetup: false }),
      });
    }
    if (url.includes('/api/v1/users/me')) {
      return Promise.resolve({
        ok: true,
        status: 200,
        json: () => Promise.resolve({ username: 'admin', role: 'admin', isActive: true }),
      });
    }
    if (url.includes('/api/v1/license')) {
      return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve({ features }) });
    }
    // Nothing else is under test: an endpoint this stub does not know answers
    // as one the daemon does not serve, which every card handles.
    return Promise.resolve({ ok: false, status: 404, json: () => Promise.resolve({}) });
  };
}

async function renderApp(): Promise<void> {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  await renderSettled(
    <QueryClientProvider client={client}>
      <ProfileProvider>
        <App />
      </ProfileProvider>
    </QueryClientProvider>,
  );
}

const licenceFetched = (): boolean =>
  mockFetch.mock.calls.some(([u]) => String(u).includes('/api/v1/license'));

beforeEach(() => {
  opened.length = 0;
  vi.stubGlobal('fetch', mockFetch);
  vi.stubGlobal('EventSource', RecordingEventSource);
});
afterEach(() => {
  mockFetch.mockReset();
  vi.unstubAllGlobals();
});

describe('the live event stream', () => {
  it('stays closed on an install without live_telemetry, and the rail reports the daemon', async () => {
    mockFetch.mockImplementation(respond([]));
    await renderApp();
    expect(licenceFetched()).toBe(true);
    expect(screen.getByTestId('rail-status')).toHaveAttribute('data-state', 'connected');
    expect(opened).toEqual([]);
    expect(screen.queryByTestId('connection-notice')).toBeNull();
  });

  it('opens once the licence includes live_telemetry', async () => {
    mockFetch.mockImplementation(respond(['live_telemetry']));
    await renderApp();
    expect(opened.map((url) => new URL(url, 'https://seed.test').pathname)).toEqual([
      '/api/v1/events',
    ]);
  });
});
