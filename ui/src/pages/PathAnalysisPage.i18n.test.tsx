/**
 * PathAnalysisPage.i18n.test.tsx — the path analysis page renders real locale
 * copy, including the `<Trans>` actions in its <GatedPreview> pitch.
 *
 * S1-14b. A `<Trans>` needs its own assertion: when the key is missing in a
 * locale, react-i18next renders the component's own children rather than
 * throwing, so the English sentence survives and a single-locale test cannot
 * see it. Both halves are asserted here — the Spanish sentence is present, and
 * the `seed license` commands inside it stay verbatim because they are typed
 * at a shell.
 */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { AppContext, type AppContextValue } from '../contexts/AppContext';
import { ProfileProvider } from '../contexts/profileContext';
import i18n from '../i18n';

const license = { features: [] as string[] };

vi.mock('../contexts/LicenseContext', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  useLicense: () => ({
    loading: false,
    hasFeature: (feature: string) => license.features.includes(feature),
  }),
}));

vi.mock('../contexts/RoleContext', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  useRole: () => ({ canWrite: true, role: 'admin', loading: false }),
}));
vi.mock('../hooks/useJobEvents', () => ({ useJobEvents: () => ({ status: 'connecting' }) }));

vi.mock('../hooks/useEngineScan', () => ({
  useEngineScan: () => ({
    running: false,
    status: { state: 'idle', jobId: '', percentComplete: 0, error: null },
    startScan: vi.fn(),
    cancelScan: vi.fn(),
  }),
}));
vi.mock('../hooks/useEnginePhase', () => ({ useEnginePhase: () => ({ phase: '' }) }));
vi.mock('../hooks/usePacketCapture', () => ({
  usePacketCapture: () => ({ state: { phase: 'idle' }, start: vi.fn(), stop: vi.fn() }),
}));
vi.mock('../hooks/useNetworkDiscoveryAutoScan', () => ({
  useNetworkDiscoveryAutoScan: () => ({ handleDeepScan: vi.fn() }),
}));

function context(overrides: Record<string, unknown> = {}): AppContextValue {
  return {
    loading: false,
    isWifi: false,
    currentInterface: 'en0',
    cards: { gateway: { gateway: '192.0.2.1' }, dns: { servers: ['192.0.2.53'] }, wifi: null },
    cardSettings: { networkDiscovery: { enabled: true } },
    networkDiscovery: null,
    scanError: null,
    triggerDeviceScan: vi.fn(),
    registerTraceHopHandler: vi.fn(() => () => undefined),
    registerPathMonitorHandler: vi.fn(() => () => undefined),
    openSettings: vi.fn(),
    openHelp: vi.fn(),
    ...overrides,
  } as unknown as AppContextValue;
}

const { PathAnalysisPage } = await import('./PathAnalysisPage');

async function renderIn(language: string, ctx: AppContextValue = context()): Promise<void> {
  await i18n.changeLanguage(language);
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <ProfileProvider>
        <AppContext.Provider value={ctx}>
          <PathAnalysisPage />
        </AppContext.Provider>
      </ProfileProvider>
    </QueryClientProvider>,
  );
  await waitFor(() => expect(document.body.textContent).not.toBe(''));
}

beforeEach(() => {
  license.features = [];
});

afterEach(async () => {
  vi.clearAllMocks();
  await i18n.changeLanguage('en');
});

// Discovery and packet capture moved here from Connectivity (2026-11-30).
// Neither is a Pro feature, so they render outside the path-analysis gate:
// the last time discovery's only mount sat behind it, an install that had
// scanned correctly showed the operator nothing (#2674).
describe('PathAnalysisPage — discovery and capture', () => {
  it('shows both on a tier without path analysis, beside the pitch', async () => {
    await renderIn('en');

    expect(screen.getByTestId('gated-preview')).toBeVisible();
    expect(screen.getByTestId('discovery-scan-button')).toBeVisible();
    expect(screen.getByTestId('discovery-empty-discovering')).toBeVisible();
    expect(screen.getByText('Packet capture')).toBeVisible();
  });

  it('shows discovery on a wireless interface too', async () => {
    await renderIn('en', context({ isWifi: true }));

    expect(screen.getByTestId('discovery-scan-button')).toBeVisible();
  });

  it('says discovery is off here rather than reporting an empty network', async () => {
    await renderIn(
      'en',
      context({ cardSettings: { networkDiscovery: { enabled: false, autoRunOnLink: false } } }),
    );

    expect(screen.getByTestId('discovery-empty-off')).toBeVisible();
    expect(screen.getByTestId('discovery-open-options')).toBeVisible();
  });
});

describe('PathAnalysisPage — real locale copy', () => {
  it('pitches the feature and both ways out of the gate in English', async () => {
    await renderIn('en');

    expect(screen.getByText('Pro feature: Path Analysis')).toBeVisible();
    expect(screen.getByText(/Trace a path hop by hop across both layers/)).toBeVisible();
    expect(screen.getByText('seed license trial')).toBeVisible();
    expect(screen.getByText('seed license activate -k <KEY>')).toBeVisible();
  });

  it('renders the licensed cards in English', async () => {
    license.features = ['path_analysis'];
    await renderIn('en');

    expect(screen.getByText('Path Discovery')).toBeVisible();
    expect(screen.getByText('Enter an IP or hostname to trace the network path.')).toBeVisible();
    expect(screen.getByText('Network Discovery')).toBeVisible();
    expect(screen.getByText('Start Scan')).toBeVisible();
    expect(screen.getByText('Path monitor')).toBeVisible();
    expect(screen.getByText('Start monitor')).toBeVisible();
    expect(screen.getByText('Multi-path')).toBeVisible();
    expect(screen.getByText('Path MTU')).toBeVisible();
  });

  it('renders the pitch in Spanish, with the commands still verbatim', async () => {
    await renderIn('es');

    expect(screen.queryByText('Pro feature: Path Analysis')).toBeNull();
    expect(screen.getByText('Función del nivel Pro: Análisis de rutas')).toBeVisible();
    expect(screen.getByText(/Rastree una ruta salto a salto/)).toBeVisible();
    // The two <code> children of the <Trans> are shell commands, not copy.
    expect(screen.getByText('seed license trial')).toBeVisible();
    expect(screen.getByText('seed license activate -k <KEY>')).toBeVisible();
  });

  it('renders the licensed cards in Spanish, with no English left behind', async () => {
    license.features = ['path_analysis'];
    await renderIn('es');

    for (const english of [
      'Path Discovery',
      'Enter an IP or hostname to trace the network path.',
      'Network Discovery',
      'Enter target',
      'Path monitor',
      'Start monitor',
      'Multi-path',
      'Find routes',
      'Path MTU',
    ]) {
      expect(screen.queryByText(english)).toBeNull();
    }

    expect(screen.getByText('Descubrimiento de ruta')).toBeVisible();
    expect(
      screen.getByText('Ingrese una IP o nombre de host para trazar la ruta de red.'),
    ).toBeVisible();
    expect(screen.getByText('Descubrimiento de red')).toBeVisible();
    expect(screen.getByText('Monitor de ruta')).toBeVisible();
    expect(screen.getByText('Iniciar monitor')).toBeVisible();
    expect(screen.getByText('Multirruta')).toBeVisible();
    expect(screen.getByText('MTU de la ruta')).toBeVisible();
    // ICMP, UDP and TCP are protocol names in both locales.
    for (const protocol of ['ICMP', 'UDP', 'TCP']) {
      expect(screen.getByText(protocol)).toBeVisible();
    }
  });
});
