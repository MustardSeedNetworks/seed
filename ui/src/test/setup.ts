// biome-ignore-all lint/nursery/useExplicitType: Test utilities - types inferred from defaults
/**
 * Test Setup and Utilities
 *
 * Purpose: Shared test configuration and mock utilities for Vitest.
 * Provides mock implementations of browser APIs (localStorage, fetch, WebSocket, etc.)
 * and common test helpers used across the test suite.
 *
 * Key Utilities:
 * - createMockLocalStorage(): Mock localStorage with spy functions
 * - Mock implementations: localStorage, fetch, WebSocket (the browser stubs
 *   jsdom lacks come from the shared test kit)
 * - Test setup: beforeEach/afterEach hooks for test isolation
 * - Environment mocks: Simulates browser APIs for testing
 *
 * Usage:
 * ```typescript
 * import { createMockLocalStorage } from '../test/setup';
 *
 * beforeEach(() => {
 *   const localStorage = createMockLocalStorage();
 *   Object.defineProperty(window, 'localStorage', { value: localStorage });
 * });
 * ```
 *
 * Dependencies: vitest, @testing-library/jest-dom
 * Applied In: All test files via vitest configuration
 */

import '@testing-library/jest-dom/vitest';

import { installBrowserStubs } from '@mustardseednetworks/ui-shared/test/browserStubs';
import { installMissingKeyGate } from '@mustardseednetworks/ui-shared/test/i18nMissingKeyGate';
import { configure } from '@testing-library/react';
import i18next from 'i18next';
import { afterAll, afterEach, beforeEach, vi } from 'vitest';
import { i18nReady } from '../i18n';

// ============================================================
// Real i18n
// ============================================================
// Initialising the real i18next (rather than mocking react-i18next with a
// fixed table) means a test that asserts on user-visible text is asserting
// on the actual locale files. The mock this replaces returned the key
// itself for anything not in its table and ignored t()'s options argument
// entirely, so defaultValue and interpolation silently vanished.
//
// The app fetches Spanish on first use; the suite reads both locales directly,
// so it loads Spanish up front.
await i18nReady;
await i18next.loadLanguages('es');

// Loading the real locale files is only half of it. Corrupting every string in
// both locales -- all 4,290 of them -- still leaves 285 of 311 tests passing,
// because almost nothing asserts on rendered copy (#1942). What no human
// catches is a key that does not resolve, because i18next then renders the key
// itself, so every test fails on any key it renders that does not resolve.
installMissingKeyGate(i18next);

// ============================================================
// Waiting
// ============================================================
// How long findBy and waitFor keep looking. The default second is too short for
// the settings drawer while other work has the machine; a wait still ends as
// soon as it is met.
configure({ asyncUtilTimeout: 10_000 });

// matchMedia, ResizeObserver, IntersectionObserver, EventSource,
// scrollIntoView and canvas getContext, none of which jsdom implements.
installBrowserStubs();

// ============================================================
// Mock localStorage
// ============================================================
export interface MockLocalStorage {
  getItem: ReturnType<typeof vi.fn>;
  setItem: ReturnType<typeof vi.fn>;
  removeItem: ReturnType<typeof vi.fn>;
  clear: () => void;
  _store: Record<string, string>;
}

export function createMockLocalStorage(): MockLocalStorage {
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
    get _store(): Record<string, string> {
      return store;
    },
  };
}

const mockLocalStorage: MockLocalStorage = createMockLocalStorage();
Object.defineProperty(window, 'localStorage', { value: mockLocalStorage });

// Export for use in tests
export { mockLocalStorage };

// ============================================================
// Mock fetch
// ============================================================
/* `vi.fn()` keeps its mock type; the cast is applied at the assignment rather
   than to the binding, so callers still see `.mockImplementation`. Typing the
   binding as `typeof fetch` — as this and app.test.tsx both did — hides every
   mock method, which only went unnoticed because test files were excluded from
   the typecheck graph (#1946). */
export const mockFetch = vi.fn();
global.fetch = mockFetch as unknown as typeof fetch;

/** Mock response type */
interface MockResponse<T> {
  ok: boolean;
  status: number;
  json: () => Promise<T>;
  text: () => Promise<string>;
  headers: Headers;
}

// Helper to create standard API responses
export function createMockResponse<T>(data: T, ok = true, status = 200): Promise<MockResponse<T>> {
  return Promise.resolve({
    ok,
    status,
    json: (): Promise<T> => Promise.resolve(data),
    text: (): Promise<string> => Promise.resolve(JSON.stringify(data)),
    headers: new Headers(),
  });
}

// Helper to create error responses
export function createMockErrorResponse(
  status = 500,
  message = 'Error',
): Promise<MockResponse<{ error: string }>> {
  return Promise.resolve({
    ok: false,
    status,
    json: (): Promise<{ error: string }> => Promise.resolve({ error: message }),
    text: (): Promise<string> => Promise.resolve(message),
    headers: new Headers(),
  });
}

// ============================================================
// Mock WebSocket
// ============================================================
export class MockWebSocket {
  static instances: MockWebSocket[] = [];
  static CONNECTING = 0;
  static OPEN = 1;
  static CLOSING = 2;
  static CLOSED = 3;

  url: string;
  readyState: number = MockWebSocket.CONNECTING;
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
    if (this.onclose) {
      this.onclose(new CloseEvent('close'));
    }
  }

  // Test helpers
  simulateOpen(): void {
    this.readyState = MockWebSocket.OPEN;
    if (this.onopen) {
      this.onopen(new Event('open'));
    }
  }

  simulateClose(code = 1000, reason = ''): void {
    this.readyState = MockWebSocket.CLOSED;
    if (this.onclose) {
      this.onclose({ code, reason, wasClean: true } as CloseEvent);
    }
  }

  simulateError(): void {
    if (this.onerror) {
      this.onerror(new Event('error'));
    }
  }

  simulateMessage(data: object): void {
    if (this.onmessage) {
      this.onmessage({ data: JSON.stringify(data) } as MessageEvent);
    }
  }

  static resetInstances(): void {
    MockWebSocket.instances = [];
  }
}

// ============================================================
// Test lifecycle hooks
// ============================================================
beforeEach(() => {
  vi.clearAllMocks();
  mockLocalStorage.clear();
  mockFetch.mockReset();
  MockWebSocket.resetInstances();
});

afterEach(() => {
  vi.restoreAllMocks();
});

// Test files share a worker. Each has a window, globals and modules of its own,
// but Node's process is the worker's, so what one file leaves there the next
// one gets.
const shared = (
  [
    ['process', process],
    ['process.env', process.env],
  ] as const
).map(([name, object]) => ({
  name,
  object,
  before: new Map(Object.entries(Object.getOwnPropertyDescriptors(object))),
}));

afterAll(() => {
  const left: string[] = [];
  for (const { name, object, before } of shared) {
    const now = new Map(Object.entries(Object.getOwnPropertyDescriptors(object)));
    for (const key of new Set([...before.keys(), ...now.keys()])) {
      const was = before.get(key);
      if (Object.is(was?.value, now.get(key)?.value)) continue;
      left.push(`${name}.${key}`);
      if (was) Object.defineProperty(object, key, was);
      else Reflect.deleteProperty(object, key);
    }
  }
  if (left.length > 0) {
    throw new Error(`This file changed ${left.join(', ')} and did not put it back`);
  }
});

// ============================================================
// Common test data factories
// ============================================================

// Auth token factory
export function createMockAuthToken(expiresInSeconds = 3600): {
  token: string;
  expiry: number;
} {
  return {
    token: `test-token-${Date.now()}`,
    expiry: Math.floor(Date.now() / 1000) + expiresInSeconds,
  };
}

/** Thresholds type */
interface MockThresholds {
  dns: { good: number; warning: number };
  gateway: { good: number; warning: number };
  link: { good: number; warning: number };
  wifi: { good: number; warning: number };
}

// Settings thresholds factory
export function createMockThresholds(): MockThresholds {
  return {
    dns: { good: 50, warning: 100 },
    gateway: { good: 20, warning: 50 },
    link: { good: 1000, warning: 100 },
    wifi: { good: -50, warning: -70 },
  };
}
