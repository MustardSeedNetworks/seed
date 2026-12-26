/**
 * Network configuration sub-section of SettingsDrawer.
 *
 * Contains the IP mode toggle (DHCP/static), static IP fields, the
 * apply button + status message, the public-IP display toggle, and
 * the VLAN/MTU controls. Pulled out of SettingsDrawer so the main
 * file stays manageable.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { SegmentedControl } from '@mustardseednetworks/ui-shared/SegmentedControl';
import { Toggle } from '@mustardseednetworks/ui-shared/Toggle';
import type { UseActionError } from '@mustardseednetworks/ui-shared/useActionError';
import type React from 'react';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../contexts/RoleContext';
import { cn, icon as iconTokens, spacing, status as statusColor } from '../../styles/theme';
import type { DisplayOptions, IpSettings, SaveStatus } from '../../types/settings';
import { ApiActionError } from '../ui/ApiActionError';
import { Network } from '../ui/Icons';
import { AddressTrial } from './AddressTrial';
import { AutoSaveIndicator } from './sections/AutoSaveIndicator';
import { MtuControl } from './sections/MtuControl';
import { VlanControl } from './sections/VlanControl';

/** Where a change that is under way may have moved Seed to. */
export interface MovedTo {
  address: string;
  canKeep: boolean;
}

interface SettingsDrawerNetworkSectionProps {
  /** The selected interface, or empty. */
  currentInterface: string;
  loadError: UseActionError['error'];
  onReload: () => void;
  ipSettings: IpSettings;
  setIpSettings: React.Dispatch<React.SetStateAction<IpSettings>>;
  dnsInput: string;
  setDnsInput: React.Dispatch<React.SetStateAction<string>>;
  saveIpSettings: () => Promise<void>;
  savingIp: boolean;
  movedTo: MovedTo | null;
  ipMessage: string | null;
  displayOptions: DisplayOptions;
  setDisplayOptions: React.Dispatch<React.SetStateAction<DisplayOptions>>;
  displayStatus: SaveStatus;
  isValidIp: (ip: string) => boolean;
}

export function SettingsDrawerNetworkSection({
  currentInterface,
  loadError,
  onReload,
  ipSettings,
  setIpSettings,
  dnsInput,
  setDnsInput,
  saveIpSettings,
  savingIp,
  movedTo,
  ipMessage,
  displayOptions,
  setDisplayOptions,
  displayStatus,
  isValidIp,
}: SettingsDrawerNetworkSectionProps): JSX.Element {
  const { t } = useTranslation('settings');
  const { canWrite } = useRole();
  const readOnlyReason = canWrite ? undefined : t('common.readOnly');

  let target: string | null = null;
  if (!currentInterface) {
    target = t('network.noInterface');
  } else if (ipSettings.interface) {
    target = t('network.changes', { interface: ipSettings.interface });
  } else if (!loadError) {
    target = t('network.loading');
  }

  const refusal = {
    '': undefined,
    dhcp: ipSettings.noDhcp,
    static: ipSettings.noStatic,
  }[ipSettings.mode];

  const { seeds } = ipSettings;
  const port = window.location.port ? `:${window.location.port}` : '';

  return (
    <CollapsibleSection
      data-testid="network-settings-section"
      readOnlyReason={readOnlyReason}
      title={
        <div className={cn('flex items-center', spacing.gap.compact)}>
          <Network className={iconTokens.size.sm} />
          <span>{t('sections.network')}</span>
        </div>
      }
    >
      {/* Network Configuration */}
      <div className="stack">
        <p className="section-title">{t('network.title')}</p>
        {target ? (
          <p className="body-small" data-testid="network-change-target">
            {target}
          </p>
        ) : null}
        <ApiActionError error={loadError} onRetry={onReload} data-testid="ip-load-error" />
        {seeds && (seeds.onTrial || seeds.kept || seeds.removed) ? (
          <AddressTrial interfaceName={ipSettings.interface} seeds={seeds} onReload={onReload} />
        ) : null}
        {/* Mode Toggle */}
        <SegmentedControl
          label={t('network.title')}
          value={ipSettings.mode}
          onChange={(mode): void =>
            setIpSettings((prev) => ({ ...prev, mode: mode === 'static' ? 'static' : 'dhcp' }))
          }
          options={[
            { value: 'dhcp', label: t('network.dhcp') },
            { value: 'static', label: t('network.static') },
          ]}
        />
        {ipSettings.interface && !ipSettings.mode ? (
          <p className="body-small" data-testid="ip-mode-unknown">
            {t('network.modeUnknown')}
          </p>
        ) : null}
        <ApiActionError error={refusal ?? null} data-testid="ip-mode-refused" />

        {/* Static IP Fields */}
        {ipSettings.mode === 'static' && (
          <div
            className={cn('stack', spacing.padding.top.heading, 'border-t border-surface-border')}
          >
            <FormField id="static-ip-address" label={t('network.ipAddress')} required>
              {(control) => (
                <Input
                  {...control}
                  aria-invalid={
                    ipSettings.address && !isValidIp(ipSettings.address)
                      ? true
                      : control['aria-invalid']
                  }
                  value={ipSettings.address}
                  onChange={(e): void =>
                    setIpSettings((prev) => ({ ...prev, address: e.target.value }))
                  }
                  placeholder="192.168.1.100"
                />
              )}
            </FormField>
            <FormField id="static-subnet-mask" label={t('network.subnetMask')} required>
              {(control) => (
                <Input
                  {...control}
                  value={ipSettings.netmask}
                  onChange={(e): void =>
                    setIpSettings((prev) => ({ ...prev, netmask: e.target.value }))
                  }
                  placeholder="24 or 255.255.255.0"
                />
              )}
            </FormField>
            <FormField id="static-gateway" label={t('network.gateway')}>
              {(control) => (
                <Input
                  {...control}
                  aria-invalid={
                    ipSettings.gateway && !isValidIp(ipSettings.gateway)
                      ? true
                      : control['aria-invalid']
                  }
                  value={ipSettings.gateway}
                  onChange={(e): void =>
                    setIpSettings((prev) => ({ ...prev, gateway: e.target.value }))
                  }
                  placeholder="192.168.1.1"
                />
              )}
            </FormField>
            <FormField
              id="static-dns-servers"
              label={t('network.dnsServers')}
              hint={t('network.dnsServersHint')}
            >
              {(control) => (
                <Input
                  {...control}
                  value={dnsInput}
                  onChange={(e): void => setDnsInput(e.target.value)}
                  placeholder="8.8.8.8, 8.8.4.4"
                />
              )}
            </FormField>
          </div>
        )}

        {seeds && !seeds.onTrial && ipSettings.mode && !refusal ? (
          <p className="body-small" data-testid="address-trial-hint">
            {t(seeds.canKeep ? 'network.trial.hint' : 'network.trial.hintCannotKeep', {
              interface: ipSettings.interface,
            })}
          </p>
        ) : null}
        {movedTo ? (
          <p className="body-small" data-testid="address-trial-moved">
            {t(movedTo.canKeep ? 'network.trial.moved' : 'network.trial.movedCannotKeep')}{' '}
            <a
              className="underline"
              href={`${window.location.protocol}//${movedTo.address}${port}`}
            >{`${movedTo.address}${port}`}</a>
          </p>
        ) : null}

        {/* Apply Button */}
        <Button
          variant="primary"
          size="md"
          className="w-full"
          onClick={saveIpSettings}
          disabled={
            !ipSettings.interface ||
            !ipSettings.mode ||
            refusal !== undefined ||
            seeds?.onTrial ||
            savingIp ||
            (ipSettings.mode === 'static' && !ipSettings.address)
          }
        >
          {savingIp ? t('network.applying') : t('network.applyIpSettings')}
        </Button>

        {ipMessage ? (
          <p className={cn('caption text-center', statusColor.text.success)}>{ipMessage}</p>
        ) : null}
      </div>
      {/* Display Options */}
      <div
        className={cn(
          'border-t border-surface-border',
          spacing.padding.top.heading,
          spacing.margin.top.heading,
        )}
      >
        <p className={cn('caption font-medium', spacing.margin.bottom.inline)}>
          {t('network.displayOptions')} <AutoSaveIndicator status={displayStatus} />
        </p>
        <div className="stack-sm">
          {/* Show Public IP */}
          <Toggle
            label={t('network.showPublicIp')}
            description={t('network.displayInNetworkCard')}
            checked={displayOptions.showPublicIp}
            onChange={(checked: boolean): void =>
              setDisplayOptions((prev) => ({
                ...prev,
                showPublicIp: checked,
              }))
            }
            className="rounded-lg border border-surface-border bg-surface-base p-3"
          />
        </div>
      </div>
      {/* VLAN Configuration */}
      <div
        className={cn(
          'border-t border-surface-border',
          spacing.padding.top.heading,
          spacing.margin.top.heading,
        )}
      >
        <p className={cn('section-title', spacing.margin.bottom.inline)}>{t('network.vlanTag')}</p>
        <VlanControl currentInterface={ipSettings.interface} />
      </div>
      {/* MTU Configuration */}
      <div
        className={cn(
          'border-t border-surface-border',
          spacing.padding.top.heading,
          spacing.margin.top.heading,
        )}
      >
        <p className={cn('section-title', spacing.margin.bottom.inline)}>
          {t('network.mtuSetting')}
        </p>
        <MtuControl currentInterface={ipSettings.interface} />
      </div>
    </CollapsibleSection>
  );
}
