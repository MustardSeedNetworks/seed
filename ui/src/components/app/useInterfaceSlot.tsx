/**
 * The rail footer's one product control: which interface Seed reads. Ethernet
 * interfaces are the options, and Wi-Fi is a mode rather than a list (the page
 * set follows it), so it is one more option. It stays offered with no Wi-Fi
 * hardware so the troubleshooting page's no-hardware view is still reachable.
 * Automatic hands the choice back to Seed.
 * An interface no administrator approved says so in its label, and choosing
 * it waits on `approve` (see useInterfaceApproval).
 */

import type { RailProductSlotProps } from '@mustardseednetworks/ui-shared/RailProductSlot';
import { EthernetPort, Wifi } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { InterfaceInfo } from '../../types/generated/categorized-interfaces-response';

export interface InterfaceSlotArgs {
  interfaces: InterfaceInfo[];
  currentInterface: string;
  isWifi: boolean;
  hasWifiInterface: boolean;
  /** Seed picks the interface itself, because nobody chose one. */
  isAutomatic: boolean;
  onInterfaceChange: (interfaceName: string) => void;
  onAutomatic: () => void;
  switchToInterfaceType: (type: 'ethernet' | 'wifi') => void;
  recommendedEthernet?: string;
  approve: (interfaceName: string) => Promise<boolean>;
}

const WIFI_VALUE = '\u0000wifi';
const AUTOMATIC_VALUE = '\u0000automatic';

/**
 * Technical interface name to a name an operator recognises.
 * enp0s1 -> "Ethernet 1", eth0 -> "Ethernet".
 */
function friendlyEthernetName(name: string): string {
  const numMatch = /(\d+)$/.exec(name);
  const num = numMatch?.[1] ? Number.parseInt(numMatch[1], 10) : 0;
  return num > 0 ? `Ethernet ${num + 1}` : 'Ethernet';
}

export function useInterfaceSlot({
  interfaces,
  currentInterface,
  isWifi,
  hasWifiInterface,
  isAutomatic,
  onInterfaceChange,
  onAutomatic,
  switchToInterfaceType,
  recommendedEthernet,
  approve,
}: InterfaceSlotArgs): RailProductSlotProps & { onSelect: (value: string) => void } {
  const { t } = useTranslation();

  const options = [
    { value: AUTOMATIC_VALUE, label: t('interface.automatic') },
    ...interfaces
      .filter((iface) => iface.type !== 'wifi')
      .map((iface) => ({
        value: iface.name,
        label: [
          friendlyEthernetName(iface.name),
          iface.name,
          iface.name === recommendedEthernet ? `(${t('interface.recommended')})` : '',
          iface.approved ? '' : `(${t('interface.needsApproval')})`,
        ]
          .filter(Boolean)
          .join(' · '),
      })),
    {
      value: WIFI_VALUE,
      label: hasWifiInterface ? t('interface.wifi') : t('interface.wifiNoHardware'),
    },
  ];

  const select = async (value: string): Promise<void> => {
    if (value === AUTOMATIC_VALUE) {
      onAutomatic();
      return;
    }
    if (value === WIFI_VALUE) {
      switchToInterfaceType('wifi');
      return;
    }
    if (await approve(value)) {
      onInterfaceChange(value);
    }
  };

  return {
    label: t('labels.interface'),
    value: isWifi ? t('interface.wifi') : friendlyEthernetName(currentInterface),
    icon: isWifi ? <Wifi /> : <EthernetPort />,
    options,
    selected: isAutomatic ? AUTOMATIC_VALUE : isWifi ? WIFI_VALUE : currentInterface,
    onSelect: (value) => {
      void select(value);
    },
    'data-testid': 'rail-product-slot',
  };
}
