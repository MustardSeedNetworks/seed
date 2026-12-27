/**
 * A failed auto-save names its section: the server's message, next step and
 * request id render beside it, stay while the inputs are unchanged, and go as
 * soon as the operator edits the section again (UI-SEED-51).
 */

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactElement } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ProfileProvider } from '../../contexts/profileContext';
import { RoleProvider } from '../../contexts/RoleContext';
import { SETTINGS_RESPONSE } from '../../test/settingsResponse';
import { SettingsDrawer } from './SettingsDrawer';

const { ApiError } = await vi.importActual<typeof import('../../api/client')>('../../api/client');

const ADDRESS_PATH = '/api/v1/telemetry/ipconfig/settings';
const SETTINGS_PATH = '/api/v1/security/devices/settings';

const { addressSettings, mockApi, mockPost, mockPut } = vi.hoisted(() => {
  const settings = { load: (): unknown => ({}) };
  const put = vi.fn<(path: string, body: unknown) => Promise<unknown>>(() => Promise.resolve({}));
  const post = vi.fn<(path: string, body: unknown) => Promise<unknown>>(() => Promise.resolve({}));
  return {
    addressSettings: settings,
    mockPost: post,
    mockPut: put,
    mockApi: {
      get: (path: string): Promise<unknown> =>
        Promise.resolve(
          path.includes('/users/me')
            ? { username: 'u', role: 'operator', isActive: true }
            : path.includes('/dhcp/rogue')
              ? {
                  servers: [],
                  enabled: false,
                  knownServers: [],
                  alertOnDetection: false,
                  interface: 'eth0',
                }
              : path.includes('/telemetry/ipconfig/settings')
                ? settings.load()
                : {},
        ),
      post: (path: string, body: unknown): Promise<unknown> => post(path, body),
      put: (path: string, body: unknown): Promise<unknown> => put(path, body),
      patch: (): Promise<unknown> => Promise.resolve({}),
      delete: (): Promise<unknown> => Promise.resolve({}),
    },
  };
});
vi.mock('../../api/client', () => ({ api: mockApi }));
vi.mock('../../api', () => ({ api: mockApi }));
vi.mock('../../contexts/LicenseContext', () => ({
  useLicense: (): { status: { features: string[] } } => ({ status: { features: [] } }),
}));

async function tick(ms: number): Promise<void> {
  await act(() => vi.advanceTimersByTimeAsync(ms));
}

beforeEach(() => {
  vi.useFakeTimers();
  mockPut.mockReset();
  mockPost.mockClear();
  addressSettings.load = (): unknown => ({ interface: 'eth0', mode: 'dhcp' });
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string) =>
      Promise.resolve(
        new Response(
          JSON.stringify(
            url.endsWith(SETTINGS_PATH)
              ? { timing: { rescanIntervalMs: 120_000 } }
              : url.endsWith('/api/v1/settings')
                ? SETTINGS_RESPONSE
                : {},
          ),
          { status: 200 },
        ),
      ),
    ),
  );
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });

function drawer(currentInterface: string): ReactElement {
  return (
    <QueryClientProvider client={queryClient}>
      <ProfileProvider>
        <RoleProvider isAuthenticated={true}>
          <SettingsDrawer
            currentInterface={currentInterface}
            onManageProfiles={() => undefined}
            isOpen={true}
            onClose={(): void => undefined}
            version="1.0.0"
          />
        </RoleProvider>
      </ProfileProvider>
    </QueryClientProvider>
  );
}

const NOTHING = { onTrial: false, kept: false, secondsLeft: 0, canKeep: true, removed: false };
const ON_TRIAL = {
  interface: 'eth0',
  mode: 'static',
  address: '192.0.2.10',
  netmask: '255.255.255.0',
  seeds: { ...NOTHING, onTrial: true, address: '192.0.2.10/24', secondsLeft: 65 },
};

async function openNetwork(): Promise<ReturnType<typeof within>> {
  await tick(0);
  fireEvent.click(screen.getByRole('tab', { name: 'Network & Discovery' }));
  const section = within(screen.getByTestId('network-settings-section'));
  fireEvent.click(section.getByRole('button', { expanded: false }));
  await tick(0);
  return section;
}

describe('SettingsDrawer save failures', () => {
  it('shows the refused discovery save until the section is edited', async () => {
    mockPut.mockRejectedValue(
      new ApiError(422, { code: 'precondition', message: 'M', hint: 'H', requestId: 'R' }, null),
    );
    render(drawer('eth0'));
    await tick(0);
    fireEvent.click(screen.getByRole('tab', { name: 'Network & Discovery' }));
    const section = within(screen.getByTestId('discovery-settings-section'));
    fireEvent.click(section.getByRole('button', { name: /^Discovery/, expanded: false }));
    await tick(0);

    const rescan = screen.getByTestId('discovery-rescan-interval');
    fireEvent.change(rescan, { target: { value: '7' } });
    await tick(800);

    const failure = screen.getByTestId('discovery-action-error');
    expect(failure).toHaveTextContent('M');
    expect(failure).toHaveTextContent('H');
    expect(failure).toHaveTextContent('R');
    await tick(5000);
    expect(screen.getByTestId('discovery-action-error')).toBeInTheDocument();

    fireEvent.change(rescan, { target: { value: '8' } });
    expect(screen.queryByTestId('discovery-action-error')).toBeNull();
  });
});

describe('SettingsDrawer network changes', () => {
  it('keeps a change on trial, and offers no second one meanwhile', async () => {
    addressSettings.load = (): unknown => ({ ...ON_TRIAL });
    render(drawer('eth0'));
    const section = await openNetwork();
    expect(section.getByTestId('address-trial-time')).toHaveTextContent('1:05');
    expect(section.getByText('sudo seed interface reset eth0').tagName).toBe('CODE');
    await tick(3000);
    expect(section.getByTestId('address-trial-time')).toHaveTextContent('1:02');
    expect(section.getByRole('button', { name: 'Apply IP Settings' })).toBeDisabled();

    addressSettings.load = (): unknown => ({
      ...ON_TRIAL,
      seeds: { ...ON_TRIAL.seeds, onTrial: false, kept: true, secondsLeft: 0 },
    });
    fireEvent.click(section.getByRole('button', { name: 'Keep it' }));
    await tick(0);
    expect(mockPost).toHaveBeenCalledExactlyOnceWith(`${ADDRESS_PATH}/keep`, {
      interface: 'eth0',
      address: '192.0.2.10/24',
    });
    expect(section.queryByTestId('address-trial-time')).toBeNull();
    expect(section.getByRole('button', { name: 'Apply IP Settings' })).toBeEnabled();

    fireEvent.click(section.getByRole('button', { name: "Back to the system's own settings" }));
    await tick(0);
    expect(mockPost).toHaveBeenLastCalledWith(`${ADDRESS_PATH}/reset`, { interface: 'eth0' });
  });

  it('goes back from a trial without touching what was kept before', async () => {
    addressSettings.load = (): unknown => ({ ...ON_TRIAL });
    render(drawer('eth0'));
    const section = await openNetwork();
    fireEvent.click(section.getByRole('button', { name: 'Go back now' }));
    await tick(0);
    expect(mockPost).toHaveBeenCalledExactlyOnceWith(`${ADDRESS_PATH}/end-trial`, {
      interface: 'eth0',
    });
  });

  it('looks again when the time is up, until the earlier settings are back', async () => {
    addressSettings.load = (): unknown => ({ ...ON_TRIAL });
    render(drawer('eth0'));
    const section = await openNetwork();
    await tick(65_000);
    expect(section.getByTestId('address-trial-time')).toHaveTextContent('0:00');
    addressSettings.load = (): unknown => ({
      ...ON_TRIAL,
      seeds: { ...ON_TRIAL.seeds, secondsLeft: 0 },
    });
    await tick(6000);
    expect(section.getByTestId('address-trial-time')).toHaveTextContent('The time is up');
    expect(section.getByRole('button', { name: 'Keep it' })).toBeDisabled();
    addressSettings.load = (): unknown => ({ interface: 'eth0', mode: 'dhcp', seeds: NOTHING });
    await tick(6000);
    expect(section.queryByTestId('address-trial')).toBeNull();
  });

  it('says why keeping was refused', async () => {
    addressSettings.load = (): unknown => ({ ...ON_TRIAL });
    mockPost.mockRejectedValueOnce(
      new ApiError(409, { code: 'conflict', message: 'M', hint: 'H', requestId: 'R' }, null),
    );
    render(drawer('eth0'));
    const section = await openNetwork();
    fireEvent.click(section.getByRole('button', { name: 'Keep it' }));
    await tick(0);
    expect(section.getByTestId('address-trial-error')).toHaveTextContent('M');
    expect(section.getByRole('button', { name: 'Keep it' })).toBeEnabled();
  });

  it('says before the change that it cannot be kept', async () => {
    addressSettings.load = (): unknown => ({
      interface: 'eth0',
      mode: 'dhcp',
      seeds: { ...NOTHING, canKeep: false },
    });
    render(drawer('eth0'));
    const section = await openNetwork();
    expect(section.getByTestId('address-trial-hint')).toHaveTextContent('It cannot be kept');
    addressSettings.load = (): unknown => ({
      ...ON_TRIAL,
      seeds: { ...ON_TRIAL.seeds, canKeep: false },
    });
    fireEvent.click(section.getByRole('button', { name: 'Apply IP Settings' }));
    await tick(0);
    expect(section.queryByRole('button', { name: 'Keep it' })).toBeNull();
    expect(section.getByTestId('address-trial-time')).not.toHaveTextContent('Keep');
    expect(section.getByRole('button', { name: 'Go back now' })).toBeEnabled();
  });

  it('says that the system itself ended the address from Seed', async () => {
    addressSettings.load = (): unknown => ({
      interface: 'eth0',
      mode: 'dhcp',
      seeds: { ...NOTHING, removed: true },
    });
    render(drawer('eth0'));
    const section = await openNetwork();
    expect(section.getByTestId('address-trial')).toHaveTextContent('have changed');
    expect(section.queryByRole('button', { name: /^(Go back|Back to)/ })).toBeNull();
  });

  it('names the new address while the change is under way', async () => {
    addressSettings.load = (): unknown => ({ interface: 'eth0', mode: 'dhcp', seeds: NOTHING });
    mockPut.mockReturnValueOnce(new Promise(() => undefined));
    render(drawer('eth0'));
    const section = await openNetwork();
    fireEvent.click(section.getByRole('radio', { name: 'Static' }));
    fireEvent.change(section.getByLabelText(/^IP Address/), { target: { value: '192.0.2.10' } });
    expect(section.queryByTestId('address-trial-moved')).toBeNull();
    fireEvent.click(section.getByRole('button', { name: 'Apply IP Settings' }));
    await tick(0);
    expect(section.getByRole('link', { name: /^192\.0\.2\.10/ })).toHaveAttribute(
      'href',
      expect.stringContaining('//192.0.2.10'),
    );
  });

  it.each([
    [true, 'sign in there and keep the change'],
    [false, 'and sign in there. The browser'],
  ])(
    'keeps naming the new address after a cut connection (can keep: %s)',
    async (canKeep, text) => {
      addressSettings.load = (): unknown => ({
        interface: 'eth0',
        mode: 'dhcp',
        seeds: { ...NOTHING, canKeep },
      });
      render(drawer('eth0'));
      const section = await openNetwork();
      fireEvent.click(section.getByRole('radio', { name: 'Static' }));
      fireEvent.change(section.getByLabelText(/^IP Address/), { target: { value: '192.0.2.10' } });
      addressSettings.load = (): unknown => {
        throw new TypeError('Failed to fetch');
      };
      mockPut.mockRejectedValueOnce(new TypeError('Failed to fetch'));
      fireEvent.click(section.getByRole('button', { name: 'Apply IP Settings' }));
      await tick(0);
      expect(section.getByRole('link', { name: /^192\.0\.2\.10/ })).toBeInTheDocument();
      expect(section.getByTestId('address-trial-moved')).toHaveTextContent(text);

      addressSettings.load = (): unknown => ON_TRIAL;
      fireEvent.click(section.getByRole('button', { name: 'Try again' }));
      await tick(0);
      expect(section.queryByTestId('address-trial-moved')).toBeNull();
      expect(section.getByRole('button', { name: 'Keep it' })).toBeEnabled();
    },
  );

  it('names no new address when the server refuses the change', async () => {
    addressSettings.load = (): unknown => ({ interface: 'eth0', mode: 'dhcp', seeds: NOTHING });
    mockPut.mockRejectedValueOnce(
      new ApiError(409, { code: 'conflict', message: 'M', hint: 'H' }, undefined),
    );
    render(drawer('eth0'));
    const section = await openNetwork();
    fireEvent.click(section.getByRole('radio', { name: 'Static' }));
    fireEvent.change(section.getByLabelText(/^IP Address/), { target: { value: '192.0.2.10' } });
    fireEvent.click(section.getByRole('button', { name: 'Apply IP Settings' }));
    await tick(0);
    expect(section.queryByTestId('address-trial-moved')).toBeNull();
  });

  it('says nothing about a trial where Seed has none', async () => {
    render(drawer('eth0'));
    const section = await openNetwork();
    expect(section.queryByTestId('address-trial-hint')).toBeNull();
    expect(section.queryByTestId('address-trial')).toBeNull();
  });

  it('offers no change that is not possible, and says why', async () => {
    addressSettings.load = (): unknown => ({
      interface: 'eth0',
      mode: '',
      noStatic: { message: 'No static address here.', hint: 'Use the system.' },
    });
    render(drawer('eth0'));
    await tick(0);
    fireEvent.click(screen.getByRole('tab', { name: 'Network & Discovery' }));
    const section = within(screen.getByTestId('network-settings-section'));
    fireEvent.click(section.getByRole('button', { expanded: false }));
    await tick(0);
    const apply = section.getByRole('button', { name: 'Apply IP Settings' });
    expect(section.getByTestId('ip-mode-unknown')).toBeInTheDocument();
    expect(apply).toBeDisabled();

    fireEvent.click(section.getByRole('radio', { name: 'Static' }));
    fireEvent.change(section.getByLabelText(/^IP Address/), { target: { value: '192.0.2.10' } });
    expect(section.queryByTestId('ip-mode-unknown')).toBeNull();
    expect(section.getByTestId('ip-mode-refused')).toHaveTextContent(
      /No static address here\..*Use the system\./,
    );
    expect(apply).toBeDisabled();

    fireEvent.click(section.getByRole('radio', { name: 'DHCP' }));
    expect(section.queryByTestId('ip-mode-refused')).toBeNull();
    expect(apply).toBeEnabled();
  });

  it('shows what the interface has after a change', async () => {
    render(drawer('eth0'));
    await tick(0);
    fireEvent.click(screen.getByRole('tab', { name: 'Network & Discovery' }));
    const section = within(screen.getByTestId('network-settings-section'));
    fireEvent.click(section.getByRole('button', { expanded: false }));
    await tick(0);
    fireEvent.click(section.getByRole('radio', { name: 'Static' }));
    fireEvent.change(section.getByLabelText(/^IP Address/), { target: { value: '192.0.2.10' } });

    addressSettings.load = (): unknown => ({
      interface: 'eth0',
      mode: 'static',
      address: '192.0.2.10',
      netmask: '255.255.255.0',
      dns: ['192.0.2.53'],
    });
    fireEvent.click(section.getByRole('button', { name: 'Apply IP Settings' }));
    await tick(0);
    expect(section.getByText('IP settings applied')).toBeInTheDocument();
    expect(section.getByLabelText(/^DNS/)).toHaveValue('192.0.2.53');
  });

  it('says why the settings could not be loaded, and loads them again', async () => {
    addressSettings.load = (): unknown =>
      Promise.reject(
        new ApiError(500, { code: 'internal', message: 'M', hint: 'H', requestId: 'R' }, null),
      );
    render(drawer('eth0'));
    await tick(0);
    fireEvent.click(screen.getByRole('tab', { name: 'Network & Discovery' }));
    const section = within(screen.getByTestId('network-settings-section'));
    fireEvent.click(section.getByRole('button', { expanded: false }));
    await tick(0);
    const failure = section.getByTestId('ip-load-error');
    expect(failure).toHaveTextContent('M');
    expect(failure).toHaveTextContent('H');
    expect(section.queryByTestId('network-change-target')).toBeNull();
    expect(section.getByRole('button', { name: 'Apply IP Settings' })).toBeDisabled();

    addressSettings.load = (): unknown => ({ interface: 'eth0', mode: 'dhcp' });
    fireEvent.click(within(failure).getByRole('button', { name: 'Try again' }));
    await tick(0);
    expect(section.queryByTestId('ip-load-error')).toBeNull();
    expect(section.getByTestId('network-change-target')).toHaveTextContent('eth0');
    expect(section.getByRole('button', { name: 'Apply IP Settings' })).toBeEnabled();
  });

  it('sends the address to the interface it was loaded for', async () => {
    mockPut.mockResolvedValue({});
    addressSettings.load = (): unknown => ({
      interface: 'eth0',
      mode: 'static',
      address: '192.0.2.10',
      netmask: '255.255.255.0',
    });
    const { rerender } = render(drawer('eth0'));
    await tick(0);
    fireEvent.click(screen.getByRole('tab', { name: 'Network & Discovery' }));
    const section = within(screen.getByTestId('network-settings-section'));
    fireEvent.click(section.getByRole('button', { expanded: false }));
    await tick(0);
    const target = (): HTMLElement | null => section.queryByTestId('network-change-target');
    const apply = section.getByRole('button', { name: 'Apply IP Settings' });
    expect(target()).toHaveTextContent('eth0');

    // Another selection: nothing can be sent until its own settings are here.
    addressSettings.load = (): unknown => ({ interface: 'eth1', mode: 'dhcp' });
    rerender(drawer('eth1'));
    expect(target()).toHaveTextContent('Reading the settings');
    expect(section.queryByTestId('ip-load-error')).toBeNull();
    expect(apply).toBeDisabled();
    fireEvent.click(apply);
    expect(mockPut).not.toHaveBeenCalled();

    await tick(0);
    expect(target()).toHaveTextContent('eth1');
    fireEvent.click(apply);
    await tick(0);
    expect(mockPut).toHaveBeenCalledExactlyOnceWith(ADDRESS_PATH, {
      interface: 'eth1',
      mode: 'dhcp',
      address: '',
      netmask: '24',
      gateway: '',
      dns: [],
    });
  });
});
