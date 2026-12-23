/**
 * D-SEED-142: on the owner's Mac a scan read "18 devices found" and showed
 * none of them; the table sat behind an icon-only header button nobody found.
 * The card now lists the strongest devices and a labelled View all button,
 * and the table it opens holds every row the scan returned.
 */
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { UseBluetoothScanReturn } from '../../hooks/useBluetoothScan';
import i18n from '../../i18n';
import type { BluetoothDevice } from '../../types/generated/bluetooth-scan-response';

// What the macOS helper's scan returns: no id, the CoreBluetooth identifier as
// the address, and a name only when the device advertises one.
function macDevice(i: number): BluetoothDevice {
  return {
    id: '',
    address: `6F1C2A0E-0000-4000-8000-${String(i).padStart(12, '0')}`,
    name: i % 3 === 0 ? '' : `Device ${i}`,
    alias: '',
    vendor: '',
    isConnected: false,
    type: 'ble',
    deviceClass: 'uncategorized',
    appearance: 0,
    rssi: i === 17 ? 0 : -40 - i,
    txPower: 0,
    estDistanceM: 0,
    isConnectable: true,
    isAuthorized: false,
    isTrusted: false,
    isPaired: false,
    isBlocked: false,
    firstSeen: '2026-12-20T00:00:00Z',
    lastSeen: '2026-12-20T00:00:00Z',
  };
}

let scan: UseBluetoothScanReturn;

vi.mock('../../hooks/useBluetoothScan', () => ({
  useBluetoothScan: (): UseBluetoothScanReturn => scan,
}));

const { BluetoothCard } = await import('./BluetoothCard');

function scanned(devices: BluetoothDevice[]): UseBluetoothScanReturn {
  return {
    status: { state: 'complete', jobId: 'j1', percentComplete: 100, error: null },
    running: false,
    result: {
      devices,
      adapterName: 'CoreBluetooth',
      scanType: 'ble',
      scanTime: '2026-12-20T00:00:00Z',
      scanDurationMs: 10000,
    },
    devices,
    stats: null,
    startScan: vi.fn(),
    cancelScan: vi.fn(),
  };
}

describe('BluetoothCard', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en');
  });

  it('lists the strongest devices on the card and every device in the table', async () => {
    const devices = Array.from({ length: 18 }, (_, i) => macDevice(i + 1));
    scan = scanned(devices);
    const user = userEvent.setup();
    render(<BluetoothCard />);

    const top = within(screen.getByTestId('bluetooth-top-devices')).getAllByRole('listitem');
    expect(top.map((li) => li.textContent)).toEqual([
      'Device 1-41 dBm',
      'Device 2-42 dBm',
      `${devices[2]?.address}-43 dBm`,
      'Device 4-44 dBm',
      'Device 5-45 dBm',
    ]);

    const viewAll = screen.getByTestId('bluetooth-view-all');
    expect(viewAll).toHaveTextContent('View all 18 devices');
    await user.click(viewAll);

    const table = within(screen.getByTestId('bluetooth-device-table'));
    // One header row plus one per device.
    expect(table.getAllByRole('row')).toHaveLength(19);
    expect(table.getByText('Device 16')).toBeInTheDocument();
  });

  it('counts what a scan found and shows the decoded company in the table', async () => {
    scan = scanned([
      { ...macDevice(1), name: 'AirPods Pro', rssi: -47, companyName: 'Apple' },
      { ...macDevice(2), name: 'Fitbit Charge', rssi: -71, vendor: 'Fitbit' },
    ]);
    const user = userEvent.setup();
    render(<BluetoothCard />);

    expect(screen.getByTestId('bluetooth-device-count')).toHaveTextContent('2');
    expect(screen.getByTestId('bluetooth-top-devices')).toHaveTextContent('AirPods Pro');

    await user.click(screen.getByTestId('bluetooth-view-all'));

    const table = within(screen.getByTestId('bluetooth-device-table'));
    expect(table.getByText('AirPods Pro')).toBeInTheDocument();
    expect(table.getByText('Apple')).toBeInTheDocument();
    expect(table.getByText('Fitbit Charge')).toBeInTheDocument();
  });

  it('offers no list before a scan has found anything', () => {
    scan = scanned([]);
    render(<BluetoothCard />);

    expect(screen.queryByTestId('bluetooth-top-devices')).not.toBeInTheDocument();
    expect(screen.queryByTestId('bluetooth-view-all')).not.toBeInTheDocument();
  });
});
