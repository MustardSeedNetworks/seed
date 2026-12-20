/**
 * SecurityPage.i18n.test.tsx — the security page renders real locale copy.
 *
 * S1-14b. The page owns no copy of its own: it is four cards in a grid, and
 * the copy a user reads belongs to them. So this suite renders the real cards
 * through the page, which is the surface an operator actually sees, rather
 * than each card in isolation.
 *
 * Writing it found the Guest Network Audit button rendering the raw
 * interpolation placeholder — `Run audit ({{count}} targets)` — in both
 * locales, because the call passed a default-value string where i18next
 * expects the options object carrying `count`.
 */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { AppContext, type AppContextValue } from '../contexts/AppContext';
import { RoleProvider } from '../contexts/RoleContext';
import i18n from '../i18n';

const state = {
  targets: [{ label: 'EMR', address: '10.0.0.5' }] as { label: string; address: string }[],
};

vi.mock('../hooks/useGuestNetworkAudit', () => ({
  useGuestNetworkAudit: () => ({
    settings: { enabled: true, targets: state.targets },
    setSettings: vi.fn(),
    saveSettings: vi.fn(),
    runAudit: vi.fn(),
    report: null,
    loading: false,
    running: false,
    error: null,
  }),
}));

vi.mock('../hooks/useInsecurePortScan', () => ({
  useInsecurePortScan: () => ({
    result: null,
    scanning: false,
    error: null,
    scan: vi.fn(),
    reset: vi.fn(),
  }),
}));

vi.mock('../hooks/useBluetoothScan', () => ({
  useBluetoothScan: () => ({
    status: { state: 'idle', jobId: null, percentComplete: 0, error: null },
    running: false,
    result: null,
    devices: [],
    stats: null,
    startScan: vi.fn(),
    cancelScan: vi.fn(),
  }),
}));

const mockGet = vi.fn<(path: string) => Promise<unknown>>();
vi.mock('../api', () => ({
  api: { get: (path: string): Promise<unknown> => mockGet(path), post: vi.fn() },
}));

// NetworkDiscoveryCard joined this page with #2674 and mounts the jobs-spine
// hooks; the global EventSource stub is an arrow function and so cannot be
// `new`-ed, the same blocker documented in NetworkDiscoveryCard.test.tsx.
vi.mock('../hooks/useEngineScan', () => ({
  useEngineScan: () => ({
    running: false,
    status: { state: 'idle', jobId: '', percentComplete: 0, error: null },
    startScan: vi.fn().mockResolvedValue(undefined),
    cancelScan: vi.fn().mockResolvedValue(undefined),
  }),
}));

vi.mock('../hooks/useEnginePhase', () => ({ useEnginePhase: () => ({ phase: '' }) }));

vi.mock('../hooks/useNetworkDiscoveryAutoScan', () => ({
  useNetworkDiscoveryAutoScan: () => ({ handleDeepScan: vi.fn().mockResolvedValue(undefined) }),
}));

const { SecurityPage } = await import('./SecurityPage');

function context(): AppContextValue {
  return {
    loading: false,
    cardSettings: { networkDiscovery: { enabled: true, autoRunOnLink: true } },
    networkDiscovery: null,
    scanError: null,
    triggerDeviceScan: vi.fn(),
    openSettings: vi.fn(),
    openHelp: vi.fn(),
  } as unknown as AppContextValue;
}

async function mount(language: string): Promise<void> {
  await i18n.changeLanguage(language);
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <RoleProvider isAuthenticated={true}>
        <AppContext.Provider value={context()}>
          <SecurityPage />
        </AppContext.Provider>
      </RoleProvider>
    </QueryClientProvider>,
  );
}

async function renderIn(language: string): Promise<void> {
  await mount(language);
  // The MFA status line only appears once the status request resolves.
  expect(await screen.findByText(i18n.t('cards:mfa.none'))).toBeVisible();
}

beforeEach(() => {
  mockGet.mockReset();
  state.targets = [{ label: 'EMR', address: '10.0.0.5' }];
  mockGet.mockImplementation((path: string) => {
    if (path.includes('/users/me')) {
      return Promise.resolve({ username: 'u', role: 'admin', isActive: true });
    }
    if (path.includes('/subnets/pending')) {
      return Promise.resolve([]);
    }
    return Promise.resolve({
      totpEnabled: false,
      webauthnEnabled: false,
      webauthnCredentialCount: 0,
    });
  });
});

afterEach(async () => {
  vi.clearAllMocks();
  await i18n.changeLanguage('en');
});

describe('SecurityPage — real locale copy', () => {
  it('waits for MFA status even when the other card controls have rendered', async () => {
    let resolveStatus!: (value: unknown) => void;
    const status = new Promise<unknown>((resolve) => {
      resolveStatus = resolve;
    });
    mockGet.mockImplementation((path: string) =>
      path.includes('/users/me')
        ? Promise.resolve({ username: 'u', role: 'admin', isActive: true })
        : status,
    );
    await mount('en');
    try {
      await waitFor(() => expect(screen.getAllByRole('button').length).toBeGreaterThan(2));
      await act(async () => {
        await Promise.resolve();
      });
      expect(screen.queryByText('No second factor enrolled')).toBeNull();
    } finally {
      await act(async () => {
        resolveStatus({ totpEnabled: false, webauthnEnabled: false, webauthnCredentialCount: 0 });
      });
    }
    // Waited for only from here: findByText's one-second clock must not start
    // at render, or a slow host spends it before the status is even resolved.
    expect(await screen.findByText('No second factor enrolled')).toBeVisible();
  });

  /* #2674: the posture cards below assess discovered devices, but the page
     never showed the inventory they work from, nor why it could be empty. */
  it('leads with the discovered-device list and says it is still sweeping', async () => {
    await renderIn('en');

    expect(screen.getByTestId('discovery-scan-button')).toBeVisible();
    expect(screen.getByTestId('discovery-empty-discovering')).toBeVisible();
  });

  it('renders the four card titles and their controls in English', async () => {
    await renderIn('en');

    expect(screen.getByText('Multi-factor authentication')).toBeVisible();
    expect(screen.getByText('Guest Network Audit')).toBeVisible();
    expect(screen.getByText('Insecure Port Scan')).toBeVisible();
    expect(screen.getByText('Bluetooth')).toBeVisible();

    expect(screen.getByText('No second factor enrolled')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Set up TOTP' })).toBeVisible();
    expect(screen.getByRole('button', { name: 'Add passkey' })).toBeVisible();
    expect(screen.getByRole('button', { name: 'Scan for insecure ports' })).toBeVisible();
    expect(screen.getByRole('button', { name: 'Scan for devices' })).toBeVisible();
  });

  it('counts the audit targets in the button instead of showing the placeholder', async () => {
    await renderIn('en');

    // One configured target: singular, and no `{{count}}` on screen.
    expect(screen.getByRole('button', { name: 'Run audit (1 target)' })).toBeVisible();
    expect(screen.queryByText(/\{\{count\}\}/)).toBeNull();
  });

  it('pluralises the audit target count', async () => {
    state.targets = [
      { label: 'EMR', address: '10.0.0.5' },
      { label: 'PACS', address: '10.0.0.6' },
    ];
    await renderIn('en');

    expect(screen.getByRole('button', { name: 'Run audit (2 targets)' })).toBeVisible();
  });

  it('renders Spanish under es, with no English left behind', async () => {
    await renderIn('es');

    for (const english of [
      'Multi-factor authentication',
      'No second factor enrolled',
      'Guest Network Audit',
      'Insecure Port Scan',
    ]) {
      expect(screen.queryByText(english)).toBeNull();
    }
    for (const english of [
      'Set up TOTP',
      'Add passkey',
      'Scan for insecure ports',
      'Scan for devices',
    ]) {
      expect(screen.queryByRole('button', { name: english })).toBeNull();
    }

    expect(screen.getByText('Autenticación de múltiples factores')).toBeVisible();
    expect(screen.getByText('Sin segundo factor registrado')).toBeVisible();
    expect(screen.getByText('Auditoría de red de invitados')).toBeVisible();
    expect(screen.getByText('Escaneo de puertos inseguros')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Configurar TOTP' })).toBeVisible();
    expect(screen.getByRole('button', { name: 'Ejecutar auditoría (1 objetivo)' })).toBeVisible();
    expect(screen.queryByText(/\{\{count\}\}/)).toBeNull();
  });

  it('leaves the protocol names alone under es', async () => {
    await renderIn('es');

    // Bluetooth and TOTP are the names of the things, not copy.
    expect(screen.getByText('Bluetooth')).toBeVisible();
    expect(screen.getByRole('button', { name: /TOTP/ })).toBeVisible();
  });
});
