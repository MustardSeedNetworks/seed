/**
 * VendorDevices: the devices Cisco Meraki's Dashboard and Palo Alto's API last
 * reported (P-D12, seed#3519). A vendor whose integration is off, or has not
 * been read yet, shows nothing, so most installs never see this.
 */

import { Card } from '@mustardseednetworks/ui-shared/Card';
import { DataTable, type DataTableColumn } from '@mustardseednetworks/ui-shared/DataTable';
import { EmptyState } from '@mustardseednetworks/ui-shared/EmptyState';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { useTableLabels } from '@mustardseednetworks/ui-shared/useTableLabels';
import { useQuery } from '@tanstack/react-query';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api/client';
import type { Vendor } from '../../hooks/useVendorIntegration';
import type { MerakiDevicesResponse } from '../../types/generated/meraki-devices-response';
import type { PaloAltoDevicesResponse } from '../../types/generated/paloalto-devices-response';

const NONE = '—';

/** Both vendors' devices in one shape, with the organization or manager as owner. */
interface VendorDevice {
  serial: string;
  name: string;
  owner: string;
  model: string;
  address: string;
  software: string;
  status: string;
}

export function VendorDevices(): JSX.Element {
  const meraki = useQuery({
    queryKey: ['vendor-devices', 'meraki'],
    queryFn: () => api.get<MerakiDevicesResponse>('/api/v1/integrations/meraki/devices'),
  });
  const paloalto = useQuery({
    queryKey: ['vendor-devices', 'paloalto'],
    queryFn: () => api.get<PaloAltoDevicesResponse>('/api/v1/integrations/paloalto/devices'),
  });
  return (
    <>
      {meraki.data?.readAt ? (
        <VendorTable
          vendor="meraki"
          readAt={meraki.data.readAt}
          devices={meraki.data.devices.map((device) => ({
            serial: device.serial,
            name: device.name ?? '',
            owner: device.organizationName,
            model: device.model ?? '',
            address: device.lanIp ?? '',
            software: device.firmware ?? '',
            status: device.status ?? '',
          }))}
        />
      ) : null}
      {paloalto.data?.readAt ? (
        <VendorTable
          vendor="paloalto"
          readAt={paloalto.data.readAt}
          devices={paloalto.data.devices.map((device) => ({
            serial: device.serial,
            name: device.hostname ?? '',
            owner: device.managedBy ?? '',
            model: device.model ?? '',
            address: device.ipAddress ?? '',
            software: device.swVersion ?? '',
            status: device.status,
          }))}
        />
      ) : null}
    </>
  );
}

function VendorTable({
  vendor,
  readAt,
  devices,
}: {
  vendor: Vendor;
  readAt: string;
  devices: VendorDevice[];
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const locale = useLocale();
  const labels = useTableLabels<VendorDevice>({ loading: t('common:status.loading') });
  const title = t(`vendorDevices.${vendor}.title`);
  const columns: DataTableColumn<VendorDevice>[] = [
    {
      key: 'name',
      header: t('vendorDevices.name'),
      cell: (device) => device.name || device.serial,
      sortValue: (device) => device.name || device.serial,
    },
    {
      key: 'owner',
      header: t(`vendorDevices.${vendor}.owner`),
      cell: (device) => device.owner || NONE,
      sortValue: (device) => device.owner,
    },
    { key: 'model', header: t('vendorDevices.model'), cell: (device) => device.model || NONE },
    {
      key: 'serial',
      header: t('vendorDevices.serial'),
      cell: (device) => <span className="figure">{device.serial}</span>,
    },
    {
      key: 'address',
      header: t('vendorDevices.address'),
      cell: (device) => <span className="figure">{device.address || NONE}</span>,
    },
    {
      key: 'software',
      header: t('vendorDevices.software'),
      cell: (device) => <span className="figure">{device.software || NONE}</span>,
    },
    {
      key: 'status',
      header: t('vendorDevices.status'),
      cell: (device) => device.status || NONE,
      sortValue: (device) => device.status,
    },
  ];
  return (
    <Card title={title}>
      <div data-testid={`vendor-devices-${vendor}`} className="space-y-2">
        <p className="text-sm text-text-secondary">
          {t('vendorDevices.readAt', { time: new Date(readAt).toLocaleString(locale) })}
        </p>
        <DataTable
          rows={devices}
          columns={columns}
          getRowKey={(device) => device.serial}
          caption={title}
          labels={labels}
          pageSize={25}
          defaultSort={{ key: 'name', direction: 'asc' }}
          empty={<EmptyState title={t('vendorDevices.none')} />}
        />
      </div>
    </Card>
  );
}
