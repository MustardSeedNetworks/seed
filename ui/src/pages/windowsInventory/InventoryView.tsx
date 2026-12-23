/** InventoryView: a host's operating system, hardware, disks, adapters and software. */

import { DataTable, type DataTableColumn } from '@mustardseednetworks/ui-shared/DataTable';
import { EmptyState } from '@mustardseednetworks/ui-shared/EmptyState';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { useTableLabels } from '@mustardseednetworks/ui-shared/useTableLabels';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { formatBytes } from '../../lib/format';
import type {
  Disk,
  NetworkAdapter,
  Program,
  WMIInventoryResponse,
} from '../../types/generated/wmi-inventory-response';
import { DetailFacts } from '../../ui/ListDetail';

const NONE = '—';

function when(value: string | undefined, locale: string): string {
  return value ? new Date(value).toLocaleString(locale) : NONE;
}

export function InventoryView({
  collectedAt,
  inventory,
}: Pick<WMIInventoryResponse, 'collectedAt' | 'inventory'>): JSX.Element {
  const { t } = useTranslation('pages');
  const locale = useLocale();
  const { os, system, firmware, processors, disks, adapters, software } = inventory;

  const diskColumns: DataTableColumn<Disk>[] = [
    { key: 'deviceId', header: t('windowsInventory.disk'), cell: (disk) => disk.deviceId },
    {
      key: 'size',
      header: t('windowsInventory.size'),
      align: 'right',
      cell: (disk) => formatBytes(disk.sizeBytes),
    },
    {
      key: 'free',
      header: t('windowsInventory.free'),
      align: 'right',
      cell: (disk) => formatBytes(disk.freeBytes),
    },
  ];
  const adapterColumns: DataTableColumn<NetworkAdapter>[] = [
    {
      key: 'description',
      header: t('windowsInventory.adapter'),
      cell: (adapter) => adapter.description,
    },
    {
      key: 'mac',
      header: t('windowsInventory.mac'),
      cell: (adapter) => <span className="figure">{adapter.macAddress || NONE}</span>,
    },
    {
      key: 'ip',
      header: t('windowsInventory.addresses'),
      cell: (adapter) => <span className="figure">{adapter.ipAddresses.join(', ') || NONE}</span>,
    },
  ];
  const softwareColumns: DataTableColumn<Program>[] = [
    {
      key: 'name',
      header: t('windowsInventory.program'),
      cell: (program) => program.name,
      sortValue: (program) => program.name.toLowerCase(),
    },
    {
      key: 'version',
      header: t('windowsInventory.version'),
      cell: (program) => <span className="figure">{program.version || NONE}</span>,
    },
    {
      key: 'vendor',
      header: t('windowsInventory.vendor'),
      cell: (program) => program.vendor || NONE,
      sortValue: (program) => program.vendor.toLowerCase(),
    },
  ];

  return (
    <div data-testid="windows-inventory" className="space-y-4">
      <DetailFacts
        items={[
          {
            label: t('windowsInventory.os'),
            prose: true,
            value: [os.caption, os.architecture].filter(Boolean).join(', '),
          },
          {
            label: t('windowsInventory.build'),
            value: [os.version, os.buildNumber].filter(Boolean).join(' / '),
          },
          { label: t('windowsInventory.lastBoot'), value: when(os.lastBootUpTime, locale) },
          { label: t('windowsInventory.installed'), value: when(os.installDate, locale) },
          {
            label: t('windowsInventory.hardware'),
            prose: true,
            value: [system.manufacturer, system.model].filter(Boolean).join(' ') || NONE,
          },
          { label: t('windowsInventory.serial'), value: firmware.serialNumber || NONE },
          { label: t('windowsInventory.firmware'), value: firmware.version || NONE },
          { label: t('windowsInventory.domain'), value: system.domain || NONE },
          { label: t('windowsInventory.memory'), value: formatBytes(system.memoryBytes) },
          {
            label: t('windowsInventory.processors'),
            prose: true,
            value:
              processors
                .map((cpu) =>
                  t('windowsInventory.processor', {
                    name: cpu.name,
                    cores: cpu.cores,
                    logical: cpu.logicalCores,
                  }),
                )
                .join('; ') || NONE,
          },
          {
            label: t('windowsInventory.collected'),
            testId: 'windows-inventory-collected',
            value: when(collectedAt, locale),
          },
        ]}
      />
      <Section
        heading={t('windowsInventory.disksHeading')}
        rows={disks}
        columns={diskColumns}
        rowKey={(disk) => disk.deviceId}
      />
      <Section
        heading={t('windowsInventory.adaptersHeading')}
        rows={adapters}
        columns={adapterColumns}
        rowKey={(adapter) => `${adapter.description}|${adapter.macAddress}`}
      />
      <Section
        heading={t('windowsInventory.softwareHeading')}
        rows={software}
        columns={softwareColumns}
        rowKey={(program) => `${program.name}|${program.version}|${program.vendor}`}
        sortBy="name"
      />
    </div>
  );
}

function Section<T>({
  heading,
  rows,
  columns,
  rowKey,
  sortBy,
}: {
  heading: string;
  rows: T[];
  columns: DataTableColumn<T>[];
  rowKey: (row: T) => string;
  sortBy?: string;
}): JSX.Element {
  const { t } = useTranslation('pages');
  const labels = useTableLabels<T>({ loading: t('windowsInventory.loading') });
  return (
    <section className="space-y-1.5">
      <h3 className="kicker">{heading}</h3>
      <DataTable
        rows={rows}
        columns={columns}
        getRowKey={rowKey}
        caption={heading}
        labels={labels}
        pageSize={10}
        {...(sortBy ? { defaultSort: { key: sortBy, direction: 'asc' as const } } : {})}
        empty={<EmptyState title={t('windowsInventory.noneReported')} />}
      />
    </section>
  );
}
