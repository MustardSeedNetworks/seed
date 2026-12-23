/**
 * WindowsInventoryPreview: the sample body <GatedPreview> shows for
 * /windows-inventory, the real InventoryView over a fixture typed by the wire
 * type, so a shape change breaks the build rather than the sample.
 */

import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { InventoryView } from '../../pages/windowsInventory/InventoryView';
import type { Inventory } from '../../types/generated/wmi-inventory-response';
import { DetailPane } from '../../ui/ListDetail';

const GIB = 1024 ** 3;

const SAMPLE: Inventory = {
  os: {
    caption: 'Windows',
    version: '10.0.26100',
    buildNumber: '26100',
    architecture: '64-bit',
    installDate: '2026-01-12T08:00:00Z',
    lastBootUpTime: '2026-03-01T03:00:00Z',
  },
  system: {
    manufacturer: 'Dell',
    model: 'PowerEdge R660',
    domain: 'example.com',
    memoryBytes: 64 * GIB,
  },
  firmware: { serialNumber: 'EXAMPLE1', version: '2.3.5' },
  processors: [{ name: 'EPYC-9124', cores: 12, logicalCores: 24 }],
  disks: [{ deviceId: 'C:', sizeBytes: 480 * GIB, freeBytes: 212 * GIB }],
  adapters: [
    {
      description: 'X710 10GbE',
      macAddress: '00:00:5E:00:53:10',
      ipAddresses: ['192.0.2.10'],
    },
  ],
  software: [
    { name: 'PostgreSQL 17', version: '17.2', vendor: 'PostgreSQL' },
    { name: '7-Zip', version: '24.09', vendor: '7-zip.org' },
  ],
};

export function WindowsInventoryPreview(): JSX.Element {
  const { t } = useTranslation('pages');
  return (
    <DetailPane
      eyebrow={t('windowsInventory.selectedHost')}
      title="app-server-01"
      meta="192.0.2.10:5986"
    >
      <InventoryView collectedAt="2026-03-04T09:00:00Z" inventory={SAMPLE} />
    </DetailPane>
  );
}
