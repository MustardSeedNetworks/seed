/**
 * The shell's daemon banner, through the real App: /__version unreachable shows
 * "Can't reach Seed daemon, retrying"; /__version answering shows nothing.
 * Split from app.test.tsx, which is at its file-size baseline.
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

class StubEventSource {
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onmessage: (() => void) | null = null;
  close(): void {}
  addEventListener(): void {}
  removeEventListener(): void {}
}

const mockFetch = vi.fn();

function respond(daemonUp: boolean) {
  return (url: string): Promise<unknown> => {
    if (url.includes('/__version')) {
      return daemonUp
        ? Promise.resolve({ ok: true, json: () => Promise.resolve({}) })
        : Promise.reject(new TypeError('Failed to fetch'));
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
    // Every other endpoint is absent: an empty 200 would hand each card a
    // response missing the fields its type promises.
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

beforeEach(() => {
  vi.stubGlobal('fetch', mockFetch);
  vi.stubGlobal('EventSource', StubEventSource);
});
afterEach(() => {
  mockFetch.mockReset();
  vi.unstubAllGlobals();
});

describe('daemon banner in the shell', () => {
  it('shows the banner when /__version is unreachable', async () => {
    mockFetch.mockImplementation(respond(false));
    await renderApp();
    expect(screen.getByTestId('daemon-banner')).toHaveTextContent(
      "Can't reach Seed daemon, retrying",
    );
  });

  it('shows no banner when /__version answers', async () => {
    mockFetch.mockImplementation(respond(true));
    await renderApp();
    expect(screen.getAllByText('Seed').length).toBeGreaterThan(0);
    expect(mockFetch.mock.calls.some(([u]) => String(u).includes('/__version'))).toBe(true);
    expect(screen.queryByTestId('daemon-banner')).toBeNull();
  });
});
