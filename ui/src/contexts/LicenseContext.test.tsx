/**
 * LicenseContext tests — cover the fetch-on-authenticated contract and the
 * fail-closed defaults, plus the auth gating that stops the login screen
 * (and any other unauthenticated render) from ever calling GET /license.
 *
 * Companion to RoleContext.test.tsx's "auth gating" suite: both providers
 * were fetching unconditionally on mount before authentication settled,
 * which is what produced the spurious 401 storm behind seed#2422.
 */

import { act, render, renderHook, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import i18n from '../i18n';
import { LicenseProvider, type LicenseStatus, useLicense } from './LicenseContext';

const mockGet = vi.fn<(path: string) => Promise<unknown>>();
let refused: (() => void) | null = null;
vi.mock('../api/client', () => ({
  api: {
    get: (path: string): Promise<unknown> => mockGet(path),
  },
  setActionRefusedCallback: (callback: (() => void) | null): void => {
    refused = callback;
  },
}));

const status = (overrides: Partial<LicenseStatus> = {}): LicenseStatus => ({
  tier: 'free',
  tierValue: 0,
  isTrialMode: false,
  canMintTokens: false,
  activated: false,
  features: [],
  ...overrides,
});

function Consumer(): React.ReactElement {
  const { status: licenseStatus, loading } = useLicense();
  return <span>{loading ? 'loading' : (licenseStatus?.tier ?? 'none')}</span>;
}

describe('LicenseContext / useLicense', () => {
  beforeEach(() => {
    mockGet.mockReset();
  });
  afterEach(() => {
    vi.clearAllMocks();
  });

  it("names a non-Error rejection in the operator's language", async () => {
    await i18n.changeLanguage('es');
    try {
      mockGet.mockRejectedValueOnce('boom');
      const { result } = renderHook(() => useLicense(), {
        wrapper: ({ children }) => (
          <LicenseProvider isAuthenticated={true}>{children}</LicenseProvider>
        ),
      });
      await waitFor(() => expect(result.current.loading).toBe(false));
      expect(result.current.error).toBe('No se pudo cargar la licencia');
    } finally {
      await i18n.changeLanguage('en');
    }
  });

  it('throws if useLicense is called outside LicenseProvider', () => {
    const orig = console.error;
    console.error = (): void => {}; // silence React's expected error boundary log
    try {
      expect(() => render(<Consumer />)).toThrow(/inside <LicenseProvider>/);
    } finally {
      console.error = orig;
    }
  });
});

describe('LicenseProvider auth gating', () => {
  beforeEach(() => {
    mockGet.mockReset();
  });
  afterEach(() => {
    vi.clearAllMocks();
  });

  it('does not fetch /license while unauthenticated', () => {
    render(
      <LicenseProvider isAuthenticated={false}>
        <span>child</span>
      </LicenseProvider>,
    );
    expect(mockGet).not.toHaveBeenCalled();
  });

  it('fetches /license exactly once when rendered authenticated', async () => {
    mockGet.mockResolvedValueOnce(status({ tier: 'pro' }));
    render(
      <LicenseProvider isAuthenticated={true}>
        <span>child</span>
      </LicenseProvider>,
    );
    await waitFor(() => expect(mockGet).toHaveBeenCalledTimes(1));
    expect(mockGet).toHaveBeenCalledWith('/api/v1/license');
  });

  it('fetches exactly once when isAuthenticated flips from false to true', async () => {
    mockGet.mockResolvedValueOnce(status({ tier: 'pro' }));
    const { rerender } = render(
      <LicenseProvider isAuthenticated={false}>
        <span>child</span>
      </LicenseProvider>,
    );
    expect(mockGet).not.toHaveBeenCalled();

    rerender(
      <LicenseProvider isAuthenticated={true}>
        <span>child</span>
      </LicenseProvider>,
    );
    await waitFor(() => expect(mockGet).toHaveBeenCalledTimes(1));
  });

  it.each([
    ['the window gets focus', () => window.dispatchEvent(new Event('focus'))],
    ['an hour passes', () => vi.advanceTimersByTime(60 * 60 * 1000)],
    ['an action is refused', () => refused?.()],
  ])('reads the license again when %s, until signed out', async (_, happens) => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      mockGet.mockResolvedValueOnce(status({ tier: 'Pro' }));
      const view = (isAuthenticated: boolean): React.ReactElement => (
        <LicenseProvider isAuthenticated={isAuthenticated}>
          <Consumer />
        </LicenseProvider>
      );
      const { rerender } = render(view(true));
      expect(await screen.findByText('Pro')).toBeInTheDocument();

      mockGet.mockResolvedValue(status({ tier: 'Free' }));
      act(() => void happens());
      expect(await screen.findByText('Free')).toBeInTheDocument();

      rerender(view(false));
      mockGet.mockClear();
      act(() => void happens());
      expect(mockGet).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });

  it.each([
    ['30 days before the end', 30],
    ['7 days before the end', 7],
    ['at the end', 0],
  ])('reads the license again %s, without waiting for the hourly refresh', async (_, days) => {
    vi.useFakeTimers({ now: new Date('2026-12-01T00:00:00Z') });
    try {
      const mark = Date.now() + 10 * 60 * 1000;
      const expiresAt = new Date(mark + days * 24 * 60 * 60 * 1000).toISOString();
      mockGet.mockResolvedValue(status({ tier: 'Pro', expiresAt }));
      render(
        <LicenseProvider isAuthenticated={true}>
          <Consumer />
        </LicenseProvider>,
      );
      await act(() => vi.advanceTimersByTimeAsync(9 * 60 * 1000));
      expect(mockGet).toHaveBeenCalledTimes(1);
      await act(() => vi.advanceTimersByTimeAsync(2 * 60 * 1000));
      expect(mockGet).toHaveBeenCalledTimes(2);
    } finally {
      vi.useRealTimers();
    }
  });

  it('does not ask at once for an end beyond what setTimeout can wait for', async () => {
    vi.useFakeTimers({ now: new Date('2026-12-01T00:00:00Z') });
    try {
      mockGet.mockResolvedValue(status({ tier: 'Pro', expiresAt: '2099-01-15T02:00:00Z' }));
      const plan = vi.spyOn(window, 'setTimeout');
      render(
        <LicenseProvider isAuthenticated={true}>
          <Consumer />
        </LicenseProvider>,
      );
      await act(() => vi.advanceTimersByTimeAsync(60 * 1000));
      expect(mockGet).toHaveBeenCalledTimes(1);
      for (const [, wait] of plan.mock.calls) {
        expect(wait ?? 0).toBeLessThan(2 ** 31);
      }
    } finally {
      vi.restoreAllMocks();
      vi.useRealTimers();
    }
  });

  it.each([
    ['a newer answer', true, 'Free'],
    ['a sign-out', false, 'none'],
  ])('ignores an older answer that arrives after %s', async (_, stays, shown) => {
    let late: (value: unknown) => void = () => undefined;
    mockGet.mockReturnValueOnce(
      new Promise((resolve) => {
        late = resolve;
      }),
    );
    mockGet.mockResolvedValue(status({ tier: 'Free' }));
    const view = (isAuthenticated: boolean): React.ReactElement => (
      <LicenseProvider isAuthenticated={isAuthenticated}>
        <Consumer />
      </LicenseProvider>
    );
    const { rerender } = render(view(true));
    if (stays) {
      act(() => void window.dispatchEvent(new Event('focus')));
    } else {
      rerender(view(false));
    }
    expect(await screen.findByText(shown)).toBeInTheDocument();

    await act(async () => late(status({ tier: 'Pro' })));
    expect(screen.getByText(shown)).toBeInTheDocument();
  });
});
