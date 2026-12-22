/**
 * DevicesPage — the SNMP devices Seed polls, and the groups they belong to.
 *
 * Groups used to be a rail item of their own beside the targets they are made
 * of. They are a view over the same devices, so they are a tab here. The tab
 * is in the query string (`?tab=groups`) so it can be linked to and survives
 * a reload. Devices a vendor's management API reports are listed below the
 * targets while that integration is on.
 */

import { SettingsTabs } from '@mustardseednetworks/ui-shared/SettingsTabs';
import { Boxes, Target } from 'lucide-react';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'wouter';
import { DeviceGroupsPage } from './DeviceGroupsPage';
import { PollingTargetsPage } from './PollingTargetsPage';
import { VendorDevices } from './pollingTargets/VendorDevices';

type DevicesTab = 'devices' | 'groups';

const TAB_ICON = 'h-4 w-4';

export function DevicesPage(): JSX.Element {
  const { t } = useTranslation('pages');
  const [params, setParams] = useSearchParams();
  const tab: DevicesTab = params.get('tab') === 'groups' ? 'groups' : 'devices';

  return (
    <div data-testid="devices-tabs">
      <SettingsTabs
        tabs={[
          {
            id: 'devices',
            label: t('pollingTargets.tabDevices'),
            icon: <Target className={TAB_ICON} />,
          },
          {
            id: 'groups',
            label: t('deviceGroups.tabLabel'),
            icon: <Boxes className={TAB_ICON} />,
          },
        ]}
        value={tab}
        onChange={(id): void =>
          setParams(id === 'groups' ? { tab: 'groups' } : {}, { replace: true })
        }
        label={t('pollingTargets.tabsLabel')}
      >
        <div className="stack-xl">
          {tab === 'groups' ? (
            <DeviceGroupsPage />
          ) : (
            <>
              <PollingTargetsPage />
              <VendorDevices />
            </>
          )}
        </div>
      </SettingsTabs>
    </div>
  );
}
