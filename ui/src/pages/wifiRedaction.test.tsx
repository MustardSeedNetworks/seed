/**
 * When macOS withholds the network details, the Wi-Fi and Link pages say so
 * and say what to do, instead of reading as a disconnection or as empty air.
 */
import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { WiFiData } from '../components/cards/WiFiCard';
import type { WiFiChannelGraphResponse } from '../types/generated/wifi-channel-graph-response';

const REASON =
  'macOS Location Services withheld the network details from Seed. The Wi-Fi connection may still be active.';
const REMEDIATION =
  'Check the connection in System Settings > Wi-Fi. If the Seed Wi-Fi helper is installed, allow its Location Services access and keep its user session signed in. The standalone archive cannot request this permission.';

const useAppContext = vi.fn();
vi.mock('../contexts/AppContext', () => ({ useAppContext: () => useAppContext() }));
vi.mock('../contexts/useSettings', () => ({ useSettings: () => ({ thresholds: {} }) }));
vi.mock('../contexts/RoleContext', () => ({ useRole: () => ({ isAdmin: true }) }));
vi.mock('../contexts/LicenseContext', () => ({
  useLicense: () => ({ loading: false, hasFeature: () => false }),
}));
vi.mock('../hooks/useWifiVisibility', () => ({
  useWifiAirspace: () => ({ data: undefined, isLoading: true, isError: false }),
  useWifiAnomalies: () => ({ data: undefined, isLoading: true, isError: false }),
  useWifiCapture: () => ({ data: undefined, isError: false }),
}));

const { WifiPage } = await import('./WifiPage');
const { LinkPage } = await import('./LinkPage');

const withheld: WiFiData = {
  status: 'detailsWithheld',
  reason: REASON,
  remediation: REMEDIATION,
  withheldBy: 'macos',
};
const channelGraph: WiFiChannelGraphResponse = {
  interface: 'en0',
  available: true,
  error: REASON,
  remediation: REMEDIATION,
};

function serve(wifi: WiFiData): void {
  useAppContext.mockReturnValue({
    cards: { link: null, cable: null, wifi },
    loading: false,
    isWifi: true,
    displayOptions: { unitSystem: 'metric' },
    channelGraphData: channelGraph,
    channelGraphLoading: false,
  });
}

beforeEach(() => {
  useAppContext.mockReset();
});

describe('hidden Wi-Fi details', () => {
  it.each([
    ['Wi-Fi', WifiPage],
    ['Link', LinkPage],
  ])('the %s page shows the guidance, not a disconnection', (_name, Page) => {
    serve(withheld);
    render(<Page />);

    const card = screen.getByTestId('wifi-details-withheld');
    expect(card).toHaveTextContent('Wi-Fi details hidden');
    expect(card).toHaveTextContent('System Settings > Wi-Fi');
    expect(card).toHaveTextContent('standalone archive cannot request this permission');
    expect(screen.queryByTestId('wifi-not-associated')).not.toBeInTheDocument();
  });

  it('the Wi-Fi page reports the scan as failed rather than as no networks', () => {
    serve(withheld);
    render(<WifiPage />);

    const error = screen.getByTestId('wifi-scan-error');
    expect(error).toHaveTextContent(REASON);
    expect(error).toHaveTextContent('System Settings > Wi-Fi');
    expect(screen.queryByText('No networks detected')).not.toBeInTheDocument();
  });

  it('the Wi-Fi page keeps an association and a disconnection distinct', () => {
    serve({
      status: 'associated',
      ssid: 'permission-test-lab',
      bssid: 'aa:bb:cc:dd:ee:ff',
      channel: 44,
      signal: -52,
      frequency: 5220,
      security: 'WPA2',
    });
    const { unmount } = render(<WifiPage />);
    const associated = screen.getByTestId('wifi-associated');
    expect(associated).toHaveTextContent('permission-test-lab');
    expect(associated).toHaveTextContent('-52 dBm');
    expect(associated).toHaveTextContent('5220 MHz');
    unmount();

    serve({ status: 'notAssociated' });
    render(<WifiPage />);
    expect(screen.getByTestId('wifi-not-associated')).toHaveTextContent('Disconnected');
    expect(screen.queryByTestId('wifi-associated')).not.toBeInTheDocument();
  });
});
