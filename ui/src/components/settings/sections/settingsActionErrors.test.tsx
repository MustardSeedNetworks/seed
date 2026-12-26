/**
 * A failed settings action renders the server's message, next step and request
 * id inline, keeps them while nothing the action reads changes, and drops them
 * when it does (UI-SEED-51).
 */
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { RoleProvider } from '../../../contexts/RoleContext';

const { mockGet, mockPost, mockApi } = vi.hoisted(() => {
  const get = vi.fn<(path: string) => Promise<unknown>>();
  const post = vi.fn<(path: string, body?: unknown) => Promise<unknown>>();
  return {
    mockGet: get,
    mockPost: post,
    mockApi: {
      get: (path: string): Promise<unknown> => get(path),
      post: (path: string, body?: unknown): Promise<unknown> => post(path, body),
      put: (): Promise<unknown> => Promise.resolve({}),
      delete: (): Promise<unknown> => Promise.resolve({}),
    },
  };
});
vi.mock('../../../api', () => ({ api: mockApi }));
vi.mock('../../../api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../../api/client')>()),
  api: mockApi,
}));

const { ApiError } = await import('../../../api/client');
const { ConfigBackupsSection } = await import('./ConfigBackupsSection');
const { MtuControl } = await import('./MtuControl');
const { VlanControl } = await import('./VlanControl');
const { WiFiSettings } = await import('./WiFiSettings');

const refusal = (): InstanceType<typeof ApiError> =>
  new ApiError(422, { code: 'precondition', message: 'M', hint: 'H', requestId: 'R' }, null);

function expectFailure(testId: string): void {
  const failure = screen.getByTestId(testId);
  expect(within(failure).getByText('M')).toBeInTheDocument();
  expect(failure).toHaveTextContent('H');
  expect(failure).toHaveTextContent('R');
}

beforeEach(() => {
  mockGet.mockReset();
  mockPost.mockReset();
});

describe('ConfigBackupsSection', () => {
  it('keeps a refused backup on screen until the list changes', async () => {
    mockGet.mockImplementation((path) =>
      Promise.resolve(
        path.includes('/users/me')
          ? { username: 'u', role: 'operator', isActive: true }
          : { backups: [], current: 1, latest: 1, needsMigration: false },
      ),
    );
    mockPost.mockRejectedValue(refusal());
    const section = (
      <RoleProvider isAuthenticated={true}>
        <ConfigBackupsSection />
      </RoleProvider>
    );
    const { rerender } = render(section);
    await userEvent.click(await screen.findByRole('button', { name: /^Configuration Backups/ }));
    await waitFor(() =>
      expect(screen.getByRole('button', { name: /create backup/i })).toBeEnabled(),
    );
    await userEvent.click(screen.getByRole('button', { name: /create backup/i }));

    await waitFor(() => expectFailure('config-backups-action-error'));
    rerender(section);
    expectFailure('config-backups-action-error');
  });

  it.each([
    ['admin', true],
    ['operator', false],
  ])('lets %s restore a backup: %s', async (role, allowed) => {
    mockGet.mockImplementation((path) =>
      Promise.resolve(
        path.includes('/users/me')
          ? { username: 'u', role, isActive: true }
          : {
              backups: [{ name: 'b1', createdAt: '2026-01-02T03:04:05Z', size: 10, version: 1 }],
              current: 1,
              latest: 1,
              needsMigration: false,
            },
      ),
    );
    render(
      <RoleProvider isAuthenticated={true}>
        <ConfigBackupsSection />
      </RoleProvider>,
    );
    await userEvent.click(await screen.findByRole('button', { name: /^Configuration Backups/ }));
    await waitFor(() => expect(screen.getByRole('button', { name: 'Delete' })).toBeEnabled());
    const restore = screen.getByRole('button', { name: 'Restore' });
    await userEvent.click(restore);
    expect(screen.queryAllByRole('button', { name: 'Confirm' })).toHaveLength(allowed ? 1 : 0);
  });
});

describe('MtuControl', () => {
  it('changes nothing while no interface is selected', () => {
    render(<MtuControl currentInterface="" />);
    expect(screen.getByTestId('mtu-apply')).toBeDisabled();
  });

  it('shows a refused MTU change and drops it when the value is edited', async () => {
    mockPost.mockRejectedValue(refusal());
    render(<MtuControl currentInterface="eth0" />);
    await userEvent.click(screen.getByRole('button', { name: /apply/i }));

    await waitFor(() => expectFailure('mtu-action-error'));
    expect(mockPost).toHaveBeenCalledWith('/api/v1/network/mtu', { interface: 'eth0', mtu: 1500 });

    await userEvent.type(screen.getByRole('spinbutton'), '0');
    expect(screen.queryByTestId('mtu-action-error')).toBeNull();
  });
});

describe('VlanControl', () => {
  it('says that the interface is not approved, and how to approve it', async () => {
    mockPost.mockRejectedValue(
      new ApiError(
        403,
        {
          code: 'interface_not_approved',
          message: 'Seed may not change VLAN sub-interfaces on eth0',
          hint: 'An administrator approves it once',
          field: 'interface',
          requestId: 'R',
        },
        null,
      ),
    );
    render(<VlanControl currentInterface="eth0" />);
    await userEvent.type(screen.getByRole('spinbutton'), '10');
    await userEvent.click(screen.getByRole('button', { name: 'Add' }));

    const failure = await screen.findByTestId('vlan-action-error');
    expect(failure).toHaveTextContent('Seed may not change VLAN sub-interfaces on eth0');
    expect(failure).toHaveTextContent('An administrator approves it once');
    expect(mockPost).toHaveBeenCalledWith('/api/v1/telemetry/vlan/interface', {
      interface: 'eth0',
      vlanId: 10,
    });
  });
});

describe('WiFiSettings', () => {
  function renderWifi(name = 'wlan0'): void {
    const wifi = {
      interface: name,
      savedInterface: name,
      availableWifi: [name],
      isWireless: true,
    };
    render(
      <RoleProvider isAuthenticated={true}>
        <WiFiSettings wifiSettings={wifi} setWifiSettings={() => undefined} wifiStatus="idle" />
      </RoleProvider>,
    );
  }

  it('waits with leaving a network until the chosen adapter is saved', async () => {
    mockGet.mockImplementation((path) =>
      Promise.resolve(
        path.includes('/users/me')
          ? { username: 'u', role: 'operator', isActive: true }
          : { networks: [] },
      ),
    );
    const settings = { availableWifi: ['wlan0', 'wlan1'], isWireless: true, interface: 'wlan1' };
    const section = (savedInterface: string): ReactElement => (
      <RoleProvider isAuthenticated={true}>
        <WiFiSettings
          wifiSettings={{ ...settings, savedInterface }}
          setWifiSettings={() => undefined}
          wifiStatus="idle"
        />
      </RoleProvider>
    );
    const { rerender } = render(section('wlan0'));
    await userEvent.click(await screen.findByRole('button', { name: /^Wi-Fi/ }));
    expect(screen.getByRole('button', { name: 'Disconnect' })).toBeDisabled();

    rerender(section('wlan1'));
    await waitFor(() => expect(screen.getByRole('button', { name: 'Disconnect' })).toBeEnabled());
  });

  it('escapes an adapter name in the scan request', async () => {
    mockGet.mockResolvedValue({ networks: [] });
    renderWifi('Wi-Fi #2 & lab');
    await userEvent.click(await screen.findByRole('button', { name: /^Wi-Fi/ }));

    await waitFor(() =>
      expect(mockGet).toHaveBeenCalledWith(
        '/api/v1/wifi/wifi/scan?interface=Wi-Fi%20%232%20%26%20lab',
      ),
    );
  });

  it('shows the scan failure with its next step', async () => {
    mockGet.mockImplementation((path) => {
      if (path.includes('/users/me')) {
        return Promise.resolve({ username: 'u', role: 'operator', isActive: true });
      }
      if (path.includes('/wifi/scan')) {
        return Promise.reject(refusal());
      }
      return Promise.resolve({ networks: [] });
    });
    renderWifi();
    await userEvent.click(await screen.findByRole('button', { name: /^Wi-Fi/ }));

    await waitFor(() => expectFailure('wifi-scan-action-error'));
  });

  it('renders the scan response error and remediation', async () => {
    mockGet.mockImplementation((path) => {
      if (path.includes('/users/me')) {
        return Promise.resolve({ username: 'u', role: 'operator', isActive: true });
      }
      if (path.includes('/wifi/scan')) {
        return Promise.resolve({ networks: [], error: 'M', remediation: 'H' });
      }
      return Promise.resolve({ networks: [] });
    });
    renderWifi();
    await userEvent.click(await screen.findByRole('button', { name: /^Wi-Fi/ }));

    await waitFor(() => {
      const failure = screen.getByTestId('wifi-scan-action-error');
      expect(failure).toHaveTextContent('M');
      expect(failure).toHaveTextContent('H');
    });
  });
});
