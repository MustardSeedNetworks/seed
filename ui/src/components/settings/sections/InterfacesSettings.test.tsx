import { QueryClientProvider } from '@tanstack/react-query';
import { act, render, renderHook, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../../api/client';
import { useCardState } from '../../../hooks/useCardState';
import { getQueryClient } from '../../../lib/queryClient';
import type { MonitoredInterface } from '../../../types/generated/monitored-interfaces-response';
import { InterfacesSettings } from './InterfacesSettings';

const { mockGet, mockPut } = vi.hoisted(() => ({
  mockGet: vi.fn<(path: string) => Promise<unknown>>(),
  mockPut: vi.fn<(path: string, body: { interfaces: string[] }) => Promise<unknown>>(),
}));
vi.mock('../../../api', () => ({ api: { get: mockGet, put: mockPut } }));
vi.mock('../../../contexts/RoleContext', () => ({ useRole: () => ({ canWrite: true }) }));

const PATH = '/api/v1/interfaces/monitored';
const COUNTED = '2026-12-26T08:00:00Z';

const entry = (name: string, more: Partial<MonitoredInterface> = {}): MonitoredInterface => ({
  name,
  wireless: false,
  present: true,
  inUse: false,
  needsLicense: false,
  ...more,
});

let stored: MonitoredInterface[];

async function openSection(): Promise<void> {
  render(
    <QueryClientProvider client={getQueryClient()}>
      <InterfacesSettings />
    </QueryClientProvider>,
  );
  await userEvent.click(screen.getByRole('button', { expanded: false }));
  await screen.findByTestId('interface-group-ethernet');
}

const box = (name: string): HTMLElement =>
  within(screen.getByTestId(`interface-row-${name}`)).getByRole('checkbox');

describe('InterfacesSettings', () => {
  beforeEach(() => {
    getQueryClient().clear();
    stored = [];
    mockGet.mockReset().mockImplementation((path) =>
      Promise.resolve(
        path === PATH
          ? { interfaces: stored }
          : {
              ethernet: [{ name: 'eth0' }, { name: 'eth1', friendlyName: 'Dock' }],
              wifi: [{ name: 'wlan0', friendlyName: 'Wi-Fi (wlan0)' }],
            },
      ),
    );
    mockPut.mockReset().mockImplementation((_path, { interfaces }) => {
      stored = interfaces.map((name) => stored.find((e) => e.name === name) ?? entry(name));
      return Promise.resolve({ interfaces: stored });
    });
  });

  it('offers the interfaces of this computer and adds the chosen one to the stored list', async () => {
    await openSection();
    expect(box('eth1')).toHaveAccessibleName('Dock (eth1)');
    expect(box('wlan0')).toHaveAccessibleName('Wi-Fi (wlan0)');
    expect(box('eth1')).not.toBeChecked();

    // Someone else put one on the list after this page read it.
    stored = [entry('eth0')];
    await userEvent.click(box('eth1'));

    await waitFor(() => expect(box('eth1')).toBeChecked());
    expect(box('eth0')).toBeChecked();
    expect(mockPut).toHaveBeenCalledExactlyOnceWith(PATH, { interfaces: ['eth0', 'eth1'] });
  });

  it('keeps an unplugged interface on the list until it is taken off', async () => {
    stored = [entry('usb0', { present: false, changes: 1, countedSince: COUNTED })];
    await openSection();
    expect(screen.getByTestId('link-usb0')).toHaveTextContent(
      /^This computer does not have it now\. 1 change since /,
    );

    await userEvent.click(box('usb0'));

    await waitFor(() => expect(screen.queryByTestId('interface-row-usb0')).toBeNull());
    expect(mockPut).toHaveBeenCalledExactlyOnceWith(PATH, { interfaces: [] });
  });

  it('says what Seed saw, and which one the license leaves out', async () => {
    stored = [
      entry('eth0', { inUse: true, state: 'up', since: COUNTED, countedSince: COUNTED }),
      entry('eth1', { needsLicense: true }),
    ];
    await openSection();
    expect(screen.getByTestId('link-eth0')).toHaveTextContent(
      /^In use now\. Up, seen since .+ 0 changes since /,
    );
    expect(screen.getByTestId('link-eth1')).toHaveTextContent(/^Not watched: your license allows/);
  });

  it("shows the server's refusal and leaves the choice as it was", async () => {
    mockPut.mockRejectedValue(
      new ApiError(
        409,
        { code: 'precondition', message: 'Seed Pro watches more than one.', hint: 'Get Pro.' },
        null,
      ),
    );
    await openSection();
    await userEvent.click(box('eth1'));
    expect(await screen.findByTestId('interfaces-error')).toHaveTextContent(
      'Seed Pro watches more than one.',
    );
    expect(box('eth1')).not.toBeChecked();
    expect(box('eth1')).toBeEnabled();
  });

  it('shows a link change when the live stream reports it', async () => {
    stored = [entry('eth1', { state: 'up', since: COUNTED })];
    await openSection();
    const { result } = renderHook(() => useCardState());
    stored = [entry('eth1', { state: 'down', since: COUNTED })];

    act(() => result.current.handleMessage({ type: 'linkState', payload: { interface: 'eth1' } }));

    await waitFor(() => expect(screen.getByTestId('link-eth1')).toHaveTextContent(/^Down/));
  });
});
