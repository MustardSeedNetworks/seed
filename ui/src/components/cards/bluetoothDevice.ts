/**
 * How a discovered Bluetooth device is named and ranked, shared by the card's
 * strongest-devices list and the full device table.
 */

import type { BluetoothDevice } from '../../types/generated/bluetooth-scan-response';

/** displayName falls back through name → alias → address so a row is never blank. */
export function displayName(d: BluetoothDevice): string {
  return d.name || d.alias || d.address || '(unknown)';
}

/** rssiLabel renders the raw RSSI in dBm; 0 means the scan reported none. */
export function rssiLabel(rssi: number): string {
  return rssi === 0 ? '—' : `${rssi} dBm`;
}

export function deviceKey(d: BluetoothDevice): string {
  return d.id || d.address;
}

/** strongest returns up to n devices, strongest signal first; no RSSI ranks last. */
export function strongest(devices: BluetoothDevice[], n: number): BluetoothDevice[] {
  const rank = (d: BluetoothDevice): number => (d.rssi === 0 ? Number.NEGATIVE_INFINITY : d.rssi);
  return [...devices].sort((a, b) => rank(b) - rank(a)).slice(0, n);
}
