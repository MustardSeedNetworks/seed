/**
 * Setup that cannot be offered, through the real App: a 503 from setup/status
 * shows the daemon's reason and next step instead of a sign-in form for an
 * account that does not exist yet. Split from app.test.tsx, which is at its
 * file-size baseline.
 */
import { renderSettled } from '@mustardseednetworks/ui-shared/test/renderSettled';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './app';
import './components/setup/SetupPage';
import { ProfileProvider } from './contexts/profileContext';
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

beforeEach(() => {
  vi.stubGlobal('fetch', mockFetch);
  vi.stubGlobal('EventSource', StubEventSource);
});
afterEach(() => {
  mockFetch.mockReset();
  vi.unstubAllGlobals();
});

describe('setup that cannot be offered', () => {
  it("shows the daemon's reason, not the login form", async () => {
    mockFetch.mockImplementation((url: string) => {
      if (url.includes('/api/v1/setup/status')) {
        return Promise.resolve(
          Response.json(
            {
              code: 'unavailable',
              message: 'Setup is unavailable: the service could not write the one-time setup code.',
              hint: 'The service log names why. Run `seed setup --generate-password`.',
              requestId: 'REQ-503',
            },
            { status: 503 },
          ),
        );
      }
      return Promise.resolve({ ok: false, status: 404, json: () => Promise.resolve({}) });
    });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    await renderSettled(
      <QueryClientProvider client={client}>
        <ProfileProvider>
          <App />
        </ProfileProvider>
      </QueryClientProvider>,
    );

    const shown = screen.getByTestId('setup-status-error');
    expect(shown).toHaveTextContent('could not write the one-time setup code');
    expect(shown).toHaveTextContent('seed setup --generate-password');
    expect(screen.queryByTestId('login-submit')).not.toBeInTheDocument();
  });
});
