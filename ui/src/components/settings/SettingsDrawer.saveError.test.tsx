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

const { mockApi, mockPut } = vi.hoisted(() => {
  const put = vi.fn<(path: string, body: unknown) => Promise<unknown>>(() => Promise.resolve({}));
  return {
    mockPut: put,
    mockApi: {
      get: (path: string): Promise<unknown> =>
        Promise.resolve(
          path.includes('/users/me') ? { username: 'u', role: 'operator', isActive: true } : {},
        ),
      post: (): Promise<unknown> => Promise.resolve({}),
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

let addressSettings: () => unknown;

async function tick(ms: number): Promise<void> {
  await act(() => vi.advanceTimersByTimeAsync(ms));
}

beforeEach(() => {
  vi.useFakeTimers();
  mockPut.mockReset();
  addressSettings = (): unknown => ({ interface: 'eth0', mode: 'dhcp' });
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
                : url.endsWith(ADDRESS_PATH)
                  ? addressSettings()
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
  it('sends the address to the interface it was loaded for', async () => {
    mockPut.mockResolvedValue({});
    addressSettings = (): unknown => ({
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
    const target = section.getByTestId('network-change-target');
    const apply = section.getByRole('button', { name: 'Apply IP Settings' });
    expect(target).toHaveTextContent('eth0');

    // Another selection: nothing can be sent until its own settings are here.
    addressSettings = (): unknown => ({ interface: 'eth1', mode: 'dhcp' });
    rerender(drawer('eth1'));
    expect(apply).toBeDisabled();
    fireEvent.click(apply);
    expect(mockPut).not.toHaveBeenCalled();

    await tick(0);
    expect(target).toHaveTextContent('eth1');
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
