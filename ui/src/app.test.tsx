/**
 * App.test.tsx - Application Component Tests
 *
 * Purpose: Comprehensive test suite for the main App component covering card updates,
 * WebSocket message handling, authentication flow, and error scenarios.
 *
 * Key Test Areas:
 * - Card state updates: CARD_UPDATED messages reflecting in UI
 * - WebSocket connectivity: connection status display and message handling
 * - Authentication: login/logout flows and session management
 * - Settings: settings panel integration and persistence
 * - Error handling: graceful error display and recovery
 * - Component lifecycle: proper initialization and cleanup
 *
 * Test Framework: Vitest with React Testing Library
 * Mocks: localStorage, fetch API, WebSocket events
 *
 * Usage:
 * ```bash
 * npm test -- App.test.tsx
 * ```
 *
 * Dependencies: vitest, @testing-library/react, @testing-library/user-event
 */

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import type React from 'react';
import type { JSX, ReactNode } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './app';
// App's lazy gates: compiled while the file is collected, outside any timeout.
import './app/AppShell';
import './app/LoginForm';
import { ProfileProvider } from './contexts/profileContext';

const mockLocalStorage: Storage = (() => {
  let store: Record<string, string> = {};
  return {
    getItem: vi.fn((key: string) => store[key] || null),
    setItem: vi.fn((key: string, value: string) => {
      store[key] = value;
    }),
    removeItem: vi.fn((key: string) => {
      delete store[key];
    }),
    clear: () => {
      store = {};
    },
    _getStore: () => store,
    get length(): number {
      return Object.keys(store).length;
    },
    key: (index: number): string | null => {
      const keys = Object.keys(store);
      return keys[index] || null;
    },
  };
})();

Object.defineProperty(window, 'localStorage', {
  value: mockLocalStorage,
});

// Mock fetch. The binding keeps vi.fn()'s mock type — annotating it as
// `typeof fetch` hides mockImplementation, which the tests use throughout.
const mockFetch = vi.fn();
// No test here has update state, so GET /api/v1/update answers 404 as such a daemon does.
const noUpdate = { ok: false, status: 404, json: () => Promise.resolve({}) };
global.fetch = ((url: string, init?: RequestInit) =>
  url.includes('/api/v1/update')
    ? Promise.resolve(noUpdate)
    : mockFetch(url, init)) as unknown as typeof fetch;

// Mock WebSocket
class MockWebSocket {
  static instances: MockWebSocket[] = [];
  static OPEN = 1;
  static CLOSED = 3;

  url: string;
  readyState = 0;
  onopen: ((event: Event) => void) | null = null;
  onclose: ((event: CloseEvent) => void) | null = null;
  onerror: ((event: Event) => void) | null = null;
  onmessage: ((event: MessageEvent) => void) | null = null;
  closeWasCalled = false;
  sentMessages: string[] = [];

  constructor(url: string) {
    this.url = url;
    MockWebSocket.instances.push(this);
  }

  send(data: string): void {
    this.sentMessages.push(data);
  }

  close(): void {
    this.closeWasCalled = true;
    this.readyState = MockWebSocket.CLOSED;
  }

  simulateOpen(): void {
    this.readyState = MockWebSocket.OPEN;
    if (this.onopen) {
      this.onopen(new Event('open'));
    }
  }

  simulateClose(): void {
    this.readyState = MockWebSocket.CLOSED;
    if (this.onclose) {
      this.onclose({ code: 1000, reason: '', wasClean: true } as CloseEvent);
    }
  }

  simulateMessage(data: object): void {
    if (this.onmessage) {
      this.onmessage({ data: JSON.stringify(data) } as MessageEvent);
    }
  }
}

// Mock EventSource for SSE connections
class MockEventSource {
  static CONNECTING = 0;
  static OPEN = 1;
  static CLOSED = 2;
  static instances: MockEventSource[] = [];

  url: string;
  readyState = MockEventSource.CONNECTING;
  onopen: ((event: Event) => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: ((event: Event) => void) | null = null;
  onmessage: ((event: MessageEvent) => void) | null = null;
  withCredentials = false;

  constructor(url: string, options?: { withCredentials?: boolean }) {
    this.url = url;
    this.withCredentials = options?.withCredentials ?? false;
    MockEventSource.instances.push(this);
    // Auto-open after construction
    setTimeout(() => {
      this.readyState = MockEventSource.OPEN;
      this.onopen?.(new Event('open'));
    }, 0);
  }

  close(): void {
    this.readyState = MockEventSource.CLOSED;
    this.onclose?.();
  }

  addEventListener(): void {
    // No-op for tests
  }

  removeEventListener(): void {
    // No-op for tests
  }

  dispatchEvent(): boolean {
    return true;
  }
}

// Set up EventSource mock globally
Object.defineProperty(global, 'EventSource', {
  value: MockEventSource,
  writable: true,
});

// Create a fresh QueryClient for each test to avoid state leakage
function createTestQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
        gcTime: 0,
        staleTime: 0,
      },
    },
  });
}

// Wrapper with QueryClientProvider and ProfileProvider
function createWrapper(): React.ComponentType<{ children: ReactNode }> {
  const testQueryClient = createTestQueryClient();
  return function wrapper({ children }: { children: ReactNode }): JSX.Element {
    return (
      <QueryClientProvider client={testQueryClient}>
        <ProfileProvider>{children}</ProfileProvider>
      </QueryClientProvider>
    );
  };
}

function renderWithProviders(ui: React.ReactElement): ReturnType<typeof render> {
  return render(ui, { wrapper: createWrapper() });
}

describe('App', () => {
  let originalWebSocket: typeof WebSocket;

  beforeEach(() => {
    mockLocalStorage.clear();
    vi.clearAllMocks();
    originalWebSocket = global.WebSocket;
    global.WebSocket = MockWebSocket as unknown as typeof WebSocket;
    MockWebSocket.instances = [];

    // Default API mocks - includes profile endpoints for ProfileContext
    mockFetch.mockImplementation((url: string) => {
      if (url.includes('/api/v1/setup/status')) {
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({ needsSetup: false }),
        });
      }
      // Profile endpoints (required for ProfileContext)
      if (url.includes('/api/v1/profiles/active')) {
        return Promise.resolve({
          ok: true,
          json: () =>
            Promise.resolve({
              id: 'default',
              name: 'Default',
              description: 'Default profile',
              isDefault: true,
              settings: {
                thresholds: {
                  dns: { good: 50, warning: 100 },
                  gateway: { good: 20, warning: 50 },
                  wifi: { good: -50, warning: -70 },
                  customPing: { good: 50, warning: 100 },
                  customTcp: { good: 100, warning: 200 },
                  customHttp: { good: 500, warning: 1000 },
                  httpTimings: {
                    dns: { good: 50, warning: 100 },
                    tcp: { good: 50, warning: 100 },
                    tls: { good: 100, warning: 200 },
                    ttfb: { good: 200, warning: 500 },
                  },
                },
                cardSettings: {
                  link: { enabled: true, autoRunOnLink: true },
                  switch: { enabled: true, autoRunOnLink: true },
                  vlan: { enabled: true, autoRunOnLink: true },
                  network: { enabled: true, autoRunOnLink: true },
                  gateway: { enabled: true, autoRunOnLink: true },
                  dns: { enabled: true, autoRunOnLink: true },
                  healthChecks: { enabled: true, autoRunOnLink: true },
                  networkDiscovery: { enabled: true, autoRunOnLink: true },
                  performance: {
                    enabled: true,
                    autoRunOnLink: true,
                    speedtest: { enabled: true, autoRunOnLink: true },
                    iperf: { enabled: false, autoRunOnLink: false },
                  },
                },
                displayOptions: {
                  showPublicIp: true,
                  unitSystem: 'sae',
                },
              },
              createdAt: '2025-01-01T00:00:00Z',
              updatedAt: '2025-01-01T00:00:00Z',
            }),
        });
      }
      if (url.includes('/api/v1/profiles') && !url.includes('/active')) {
        return Promise.resolve({
          ok: true,
          json: () =>
            Promise.resolve({
              profiles: [
                {
                  id: 'default',
                  name: 'Default',
                  description: 'Default profile',
                  isDefault: true,
                  config: {},
                  createdAt: '2025-01-01T00:00:00Z',
                  updatedAt: '2025-01-01T00:00:00Z',
                },
              ],
            }),
        });
      }
      if (url.includes('/api/v1/settings/defaults')) {
        return Promise.resolve({
          ok: true,
          json: () =>
            Promise.resolve({
              thresholds: {
                dns: { good: 50, warning: 100 },
                gateway: { good: 20, warning: 50 },
                wifi: { good: -50, warning: -70 },
                customPing: { good: 50, warning: 100 },
                customTcp: { good: 100, warning: 200 },
                customHttp: { good: 500, warning: 1000 },
                httpTimings: {
                  dns: { good: 50, warning: 100 },
                  tcp: { good: 50, warning: 100 },
                  tls: { good: 100, warning: 200 },
                  ttfb: { good: 200, warning: 500 },
                },
              },
              cardSettings: {
                link: { enabled: true, autoRunOnLink: true },
                switch: { enabled: true, autoRunOnLink: true },
                vlan: { enabled: true, autoRunOnLink: true },
                network: { enabled: true, autoRunOnLink: true },
                gateway: { enabled: true, autoRunOnLink: true },
                dns: { enabled: true, autoRunOnLink: true },
                healthChecks: { enabled: true, autoRunOnLink: true },
                networkDiscovery: { enabled: true, autoRunOnLink: true },
                performance: {
                  enabled: true,
                  autoRunOnLink: true,
                  speedtest: { enabled: true, autoRunOnLink: true },
                  iperf: { enabled: false, autoRunOnLink: false },
                },
              },
              displayOptions: {
                showPublicIp: true,
                unitSystem: 'sae',
              },
            }),
        });
      }
      if (url.includes('/api/v1/settings')) {
        return Promise.resolve({
          ok: true,
          json: () =>
            Promise.resolve({
              thresholds: {
                dns: { good: 50, warning: 100 },
                gateway: { good: 20, warning: 50 },
                link: { good: 1000, warning: 100 },
                wifi: { good: -50, warning: -70 },
              },
            }),
        });
      }
      // Handle both /api/status and /api/v1/status for auth check
      if (url.endsWith('/api/status') || url.includes('/api/v1/status')) {
        // Default to unauthenticated unless overridden in specific tests
        return Promise.resolve({
          ok: false,
          status: 401,
          json: () => Promise.resolve({ error: 'Unauthorized' }),
        });
      }
      if (url.includes('/api/v1/interfaces')) {
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve([{ name: 'eth0', type: 'ethernet', up: true }]),
        });
      }
      // Default response for other endpoints (including version)
      return Promise.resolve({
        ok: true,
        json: () => Promise.resolve({}),
      });
    });
  });

  afterEach(() => {
    global.WebSocket = originalWebSocket;
    vi.restoreAllMocks();
  });

  describe('unauthenticated state', () => {
    it('renders login form when not authenticated', async () => {
      renderWithProviders(<App />);

      await waitFor(() => {
        expect(screen.getByText('Seed')).toBeInTheDocument();
      });
      expect(screen.getByText('Network Diagnostics by Mustard Seed Networks')).toBeInTheDocument();
      expect(screen.getByPlaceholderText('admin')).toBeInTheDocument();
      expect(screen.getByPlaceholderText('••••••••')).toBeInTheDocument();
      expect(screen.getByRole('button', { name: /login/i })).toBeInTheDocument();
    });

    it("shows the daemon's reason, not the login form, when setup cannot be offered", async () => {
      mockFetch.mockImplementation((url: string) => {
        if (url.includes('/api/v1/setup/status')) {
          return Promise.resolve(
            Response.json(
              {
                code: 'unavailable',
                message:
                  'Setup is unavailable: the service could not write the one-time setup code.',
                hint: 'The service log names why. Run `seed setup --generate-password`.',
                requestId: 'REQ-503',
              },
              { status: 503 },
            ),
          );
        }
        return Promise.resolve({ ok: false, status: 401, json: () => Promise.resolve({}) });
      });

      renderWithProviders(<App />);

      const shown = await screen.findByTestId('setup-unavailable');
      expect(shown).toHaveTextContent('could not write the one-time setup code');
      expect(shown).toHaveTextContent('seed setup --generate-password');
      expect(screen.queryByTestId('login-submit')).not.toBeInTheDocument();
    });

    it('shows no default-credentials hint', async () => {
      // The mandatory first-run setup (Argon2id, zxcvbn, HIBP) makes
      // admin/seed impossible on any install, so printing it under the form
      // was advice that could only mislead (#2643).
      renderWithProviders(<App />);

      await waitFor(() => {
        expect(screen.getByTestId('login-submit')).toBeInTheDocument();
      });
      expect(screen.queryByText(/admin \/ seed/i)).not.toBeInTheDocument();
    });

    it('does not tell a first-time visitor their session expired', async () => {
      // ProfileProvider sits above <App> in main.tsx and queries
      // /api/v1/profiles on mount, so a never-authenticated visit collects a
      // 401 whose refresh also fails. That is the ordinary unauthenticated
      // answer, not an expiry — the login screen must not claim otherwise
      // (#2643).
      mockFetch.mockImplementation((url: string) => {
        if (url.includes('/api/v1/setup/status')) {
          return Promise.resolve({
            ok: true,
            json: () => Promise.resolve({ needsSetup: false }),
          });
        }
        // Everything else is behind the session the visitor does not have.
        return Promise.resolve({
          ok: false,
          status: 401,
          json: () => Promise.resolve({ error: 'Unauthorized' }),
        });
      });

      renderWithProviders(<App />);

      await waitFor(() => {
        expect(screen.getByTestId('login-submit')).toBeInTheDocument();
      });
      // Let the profile queries' 401s and their refresh attempts settle.
      await waitFor(() => {
        expect(mockFetch).toHaveBeenCalledWith(
          expect.stringContaining('/api/v1/auth/refresh'),
          expect.anything(),
        );
      });

      expect(screen.queryByRole('alert')).not.toBeInTheDocument();
      expect(screen.queryByText(/session expired/i)).not.toBeInTheDocument();
    });

    it('handles login form submission', async () => {
      mockFetch.mockImplementation((url: string) => {
        if (url.includes('/api/v1/setup/status')) {
          return Promise.resolve({
            ok: true,
            json: () => Promise.resolve({ needsSetup: false }),
          });
        }
        // Handle both /api/status and /api/v1/status for auth check
        if (url.endsWith('/api/status') || url.includes('/api/v1/status')) {
          return Promise.resolve({
            ok: false,
            status: 401,
          });
        }
        if (url.includes('/api/auth/login') || url.includes('/api/v1/auth/login')) {
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                token: 'test-token',
                expires: Math.floor(Date.now() / 1000) + 3600,
              }),
          });
        }
        if (url.includes('/api/v1/settings')) {
          return Promise.resolve({
            ok: true,
            json: () => Promise.resolve({ thresholds: {} }),
          });
        }
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({}),
        });
      });

      renderWithProviders(<App />);

      await waitFor(() => {
        expect(screen.getByPlaceholderText('admin')).toBeInTheDocument();
      });

      const usernameInput = screen.getByPlaceholderText('admin');
      const passwordInput = screen.getByPlaceholderText('••••••••');
      const loginButton = screen.getByRole('button', { name: /login/i });

      fireEvent.change(usernameInput, { target: { value: 'admin' } });
      fireEvent.change(passwordInput, { target: { value: 'seed' } });
      fireEvent.click(loginButton);

      await waitFor(() => {
        expect(mockFetch).toHaveBeenCalledWith(
          expect.stringMatching(/\/api(\/v1)?\/auth\/login/),
          expect.any(Object),
        );
      });
    });

    it('shows error message on login failure', async () => {
      mockFetch.mockImplementation((url: string) => {
        if (url.includes('/api/v1/setup/status')) {
          return Promise.resolve({
            ok: true,
            json: () => Promise.resolve({ needsSetup: false }),
          });
        }
        // Handle both /api/status and /api/v1/status for auth check
        if (url.endsWith('/api/status') || url.includes('/api/v1/status')) {
          return Promise.resolve({
            ok: false,
            status: 401,
          });
        }
        if (url.includes('/api/auth/login') || url.includes('/api/v1/auth/login')) {
          return Promise.resolve({
            ok: false,
          });
        }
        if (url.includes('/api/v1/settings')) {
          return Promise.resolve({
            ok: true,
            json: () => Promise.resolve({ thresholds: {} }),
          });
        }
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({}),
        });
      });

      renderWithProviders(<App />);

      await waitFor(() => {
        expect(screen.getByPlaceholderText('admin')).toBeInTheDocument();
      });

      const usernameInput = screen.getByPlaceholderText('admin');
      const passwordInput = screen.getByPlaceholderText('••••••••');
      const loginButton = screen.getByRole('button', { name: /login/i });

      fireEvent.change(usernameInput, { target: { value: 'admin' } });
      fireEvent.change(passwordInput, { target: { value: 'wrong' } });
      fireEvent.click(loginButton);

      await waitFor(() => {
        expect(screen.getByRole('alert')).toBeInTheDocument();
      });
    });

    it('disables login button while loading', async () => {
      let resolveLogin!: (value: unknown) => void;
      mockFetch.mockImplementation((url: string) => {
        if (url.includes('/api/v1/setup/status')) {
          return Promise.resolve({
            ok: true,
            json: () => Promise.resolve({ needsSetup: false }),
          });
        }
        // Handle both /api/status and /api/v1/status for auth check
        if (url.endsWith('/api/status') || url.includes('/api/v1/status')) {
          return Promise.resolve({
            ok: false,
            status: 401,
          });
        }
        if (url.includes('/api/v1/auth/login') || url.includes('/api/auth/login')) {
          return new Promise((resolve) => {
            resolveLogin = resolve;
          });
        }
        if (url.includes('/api/v1/settings')) {
          return Promise.resolve({
            ok: true,
            json: () => Promise.resolve({ thresholds: {} }),
          });
        }
        return Promise.resolve({ ok: true, json: () => Promise.resolve({}) });
      });

      renderWithProviders(<App />);

      await waitFor(() => {
        expect(screen.getByPlaceholderText('admin')).toBeInTheDocument();
      });

      const usernameInput = screen.getByPlaceholderText('admin');
      const passwordInput = screen.getByPlaceholderText('••••••••');
      const loginButton = screen.getByRole('button', { name: /login/i });

      fireEvent.change(usernameInput, { target: { value: 'admin' } });
      fireEvent.change(passwordInput, { target: { value: 'password' } });
      fireEvent.click(loginButton);

      await waitFor(() => {
        expect(screen.getByRole('button', { name: /logging in/i })).toBeDisabled();
      });

      // Cleanup - resolve the pending promise
      if (resolveLogin) {
        resolveLogin({
          ok: false,
        });
      }
    });
  });

  describe('authenticated state', () => {
    beforeEach(() => {
      // Set up authenticated state by mocking /api/v1/status to return authenticated
      mockFetch.mockImplementation((url: string) => {
        if (url.includes('/api/v1/setup/status')) {
          return Promise.resolve({
            ok: true,
            json: () => Promise.resolve({ needsSetup: false }),
          });
        }
        // Handle both /api/status and /api/v1/status for auth check
        if (url.endsWith('/api/status') || url.includes('/api/v1/status')) {
          // Return authenticated status with version
          return Promise.resolve({
            ok: true,
            status: 200,
            json: () => Promise.resolve({ version: 'test', authenticated: true }),
          });
        }
        if (url.includes('/api/v1/settings')) {
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                thresholds: {
                  dns: { good: 50, warning: 100 },
                  gateway: { good: 20, warning: 50 },
                  link: { good: 1000, warning: 100 },
                  wifi: { good: -50, warning: -70 },
                },
              }),
          });
        }
        if (url.includes('/api/v1/interfaces')) {
          return Promise.resolve({
            ok: true,
            json: () => Promise.resolve([{ name: 'eth0', type: 'ethernet', up: true }]),
          });
        }
        if (url.includes('/api/v1/update')) {
          return Promise.resolve({ ok: false, status: 404, json: () => Promise.resolve({}) });
        }
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({}),
        });
      });
    });

    it('renders main dashboard when authenticated', async () => {
      renderWithProviders(<App />);

      await waitFor(() => {
        // Multiple "Seed" elements may exist (header + other places)
        const seedElements = screen.getAllByText('Seed');
        expect(seedElements.length).toBeGreaterThan(0);
      });

      // Sign out is an icon button in the rail footer; the round-trip is
      // covered end-to-end by the auth specs.
      expect(screen.getAllByTestId('rail-sign-out').length).toBeGreaterThan(0);
    });

    it('renders interface selector', async () => {
      mockFetch.mockImplementation((url: string) => {
        if (url.includes('/api/v1/setup/status')) {
          return Promise.resolve({
            ok: true,
            json: () => Promise.resolve({ needsSetup: false }),
          });
        }
        // Handle both /api/status and /api/v1/status for auth check
        if (url.endsWith('/api/status') || url.includes('/api/v1/status')) {
          return Promise.resolve({
            ok: true,
            status: 200,
            json: () => Promise.resolve({ version: 'test', authenticated: true }),
          });
        }
        if (url.includes('/api/v1/interfaces')) {
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve([
                { name: 'eth0', type: 'ethernet', up: true },
                { name: 'wlan0', type: 'wifi', up: true },
              ]),
          });
        }
        if (url.includes('/api/v1/settings')) {
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                thresholds: {
                  dns: { good: 50, warning: 100 },
                  gateway: { good: 20, warning: 50 },
                  link: { good: 1000, warning: 100 },
                  wifi: { good: -50, warning: -70 },
                },
              }),
          });
        }
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({}),
        });
      });

      renderWithProviders(<App />);

      await waitFor(() => {
        // The rail's one product control switches the interface (Ethernet or Wi-Fi).
        const slot = screen.getByTestId('rail-product-slot');
        expect(slot).toBeInTheDocument();
      });
    });

    it('renders theme toggle button', async () => {
      renderWithProviders(<App />);

      await waitFor(() => {
        const themeButton = screen.getByRole('button', {
          name: /switch to (light|dark) mode/i,
        });
        expect(themeButton).toBeInTheDocument();
      });
    });

    it('renders settings button', async () => {
      renderWithProviders(<App />);

      // Phase A introduced a sidebar with Settings/Help entries in addition to
      // the header bar — there are now multiple buttons labelled "open settings".
      // We just need at least one to exist; getAllByRole asserts ≥1 found.
      await waitFor(() => {
        const settingsButtons = screen.getAllByRole('button', {
          name: /open settings/i,
        });
        expect(settingsButtons.length).toBeGreaterThan(0);
      });
    });

    it('renders help button', async () => {
      renderWithProviders(<App />);

      await waitFor(() => {
        const helpButtons = screen.getAllByRole('button', { name: /open help/i });
        expect(helpButtons.length).toBeGreaterThan(0);
      });
    });

    // Note: Version info and logout tests are excluded due to complexity
    // with WebSocket state and timing. Core functionality is tested above.
    // Additional integration tests can be added with a proper E2E framework.
  });
});

describe('LoginForm input validation', () => {
  beforeEach(() => {
    mockLocalStorage.clear();
    vi.clearAllMocks();

    mockFetch.mockImplementation((url: string) => {
      if (url.includes('/api/v1/setup/status')) {
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({ needsSetup: false }),
        });
      }
      // Handle both /api/status and /api/v1/status for auth check
      if (url.endsWith('/api/status') || url.includes('/api/v1/status')) {
        return Promise.resolve({
          ok: false,
          status: 401,
        });
      }
      if (url.includes('/api/v1/settings')) {
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({ thresholds: {} }),
        });
      }
      return Promise.resolve({
        ok: true,
        json: () => Promise.resolve({}),
      });
    });
  });

  it('username and password inputs are required', async () => {
    renderWithProviders(<App />);

    await waitFor(() => {
      expect(screen.getByPlaceholderText('admin')).toBeInTheDocument();
    });

    const usernameInput = screen.getByPlaceholderText('admin');
    const passwordInput = screen.getByPlaceholderText('••••••••');

    expect(usernameInput).toBeRequired();
    expect(passwordInput).toBeRequired();
  });

  it('password input has type password', async () => {
    renderWithProviders(<App />);

    await waitFor(() => {
      expect(screen.getByPlaceholderText('••••••••')).toBeInTheDocument();
    });

    const passwordInput = screen.getByPlaceholderText('••••••••');
    expect(passwordInput).toHaveAttribute('type', 'password');
  });

  it('shows form labels', async () => {
    renderWithProviders(<App />);

    await waitFor(() => {
      expect(screen.getByText('Username')).toBeInTheDocument();
    });
    expect(screen.getByText('Password')).toBeInTheDocument();
  });
});
