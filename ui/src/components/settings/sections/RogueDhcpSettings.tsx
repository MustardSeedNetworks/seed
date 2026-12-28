/**
 * RogueDhcpSettings — turns on the detection of rogue DHCP servers, says
 * whether it runs, lists the DHCP servers it found (D-SEED-411), and keeps the list of the known ones.
 *
 * The switch and the state are two things: the detection can be on and still
 * not run, because nobody approved the interface or the system refuses the
 * capture. The server names the reason. The settings take the operator role.
 */

import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Checkbox } from '@mustardseednetworks/ui-shared/Checkbox';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../../contexts/RoleContext';
import {
  type RogueDhcpSettingsUpdate,
  useRogueDhcpConfig,
  useRogueDhcpState,
  useSaveRogueDhcp,
} from '../../../hooks/useRogueDhcp';
import { isIPv4 } from '../../../lib/ipv4';
import { parseMac } from '../../../lib/macAddress';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';
import { ShieldAlert } from '../../ui/Icons';
import { type OfferingDevice, undecided } from './knownDhcpServers';
import { ReadOnlyInfo } from './ReadOnlyInfo';
import { ROW, RogueDhcpFound } from './RogueDhcpFound';

/** Whether the detection runs, as the server last said. */
function DetectionState({ iface }: { iface: string }): JSX.Element | null {
  const { t } = useTranslation('settings');
  const { data: state } = useRogueDhcpState();
  if (!state) {
    return null;
  }
  if (state.enabled && !state.running) {
    return (
      <Alert tone="warning" data-testid="rogue-dhcp-not-running">
        <p>{state.error}</p>
        <p>{state.hint}</p>
      </Alert>
    );
  }
  return (
    <p className="body-small text-text-secondary" data-testid="rogue-dhcp-state">
      {state.running ? t('rogueDhcp.running', { interface: iface }) : t('rogueDhcp.off')}
    </p>
  );
}

export function RogueDhcpSettings(): JSX.Element {
  const { t } = useTranslation('settings');
  const { canWrite } = useRole();
  const config = useRogueDhcpConfig();
  const { mutateAsync, isPending } = useSaveRogueDhcp();
  const [draft, setDraft] = useState<RogueDhcpSettingsUpdate | null>(null);
  const [rejected, setRejected] = useState<OfferingDevice[]>([]);
  const [server, setServer] = useState('');
  const [serverError, setServerError] = useState<string | null>(null);
  const [hardware, setHardware] = useState('');
  const [hardwareError, setHardwareError] = useState<string | null>(null);
  const action = useApiActionError([draft]);

  const saved = config.data;
  const { enabled, knownServers, alertOnDetection } = draft ??
    saved ?? { enabled: false, knownServers: [], alertOnDetection: false };
  const change = (next: Partial<RogueDhcpSettingsUpdate>): void =>
    setDraft({ enabled, knownServers, alertOnDetection, ...next });

  const decisions = { known: knownServers, rejected };
  const undecidedServers = undecided(decisions);
  const locked = !canWrite || !saved || isPending;
  const readOnlyReason = canWrite ? undefined : t('rogueDhcp.readOnly');

  const addServer = (): void => {
    const ip = server.trim();
    if (!isIPv4(ip)) {
      setServerError(t('rogueDhcp.invalidServer'));
      return;
    }
    if (knownServers.some((known) => known.address === ip)) {
      setServerError(t('rogueDhcp.duplicateServer'));
      return;
    }
    const macs = hardware.split(/[\s,;]+/).filter(Boolean);
    const hardwareAddresses = macs.map(parseMac).filter((mac) => mac !== null);
    if (hardwareAddresses.length < macs.length) {
      setHardwareError(t('rogueDhcp.invalidHardware'));
      return;
    }
    change({ knownServers: [...knownServers, { address: ip, hardwareAddresses }] });
    setServer('');
    setHardware('');
  };

  const save = async (): Promise<void> => {
    const outcome = await action.run(() =>
      mutateAsync({ enabled, knownServers, alertOnDetection }),
    );
    if (outcome.ok) {
      setDraft(null);
      setRejected([]);
    }
  };

  return (
    <CollapsibleSection
      title={
        <div className="inline-flex items-center gap-compact">
          <ShieldAlert className="w-4 h-4" />
          <span>{t('rogueDhcp.title')}</span>
        </div>
      }
      defaultOpen={false}
      data-testid="rogue-dhcp-settings-section"
    >
      <div className="stack-sm">
        <p className="caption text-text-muted">{t('rogueDhcp.description')}</p>
        <DetectionState iface={saved?.interface ?? ''} />
        <RogueDhcpFound
          saved={saved?.knownServers ?? []}
          decisions={decisions}
          onChange={
            locked
              ? undefined
              : (next): void => {
                  change({ knownServers: next.known });
                  setRejected(next.rejected);
                }
          }
        />

        <Tooltip text={readOnlyReason}>
          {(description) => (
            <span className="flex items-center gap-2">
              <Checkbox
                id="rogue-dhcp-enabled"
                label={t('rogueDhcp.enabled')}
                aria-describedby={description['aria-describedby']}
                onClick={description.onClick}
                checked={enabled}
                disabled={locked}
                onChange={(next): void => change({ enabled: next })}
              />
              <ReadOnlyInfo description={description} reason={readOnlyReason} />
            </span>
          )}
        </Tooltip>
        <Checkbox
          id="rogue-dhcp-alert"
          label={t('rogueDhcp.alert')}
          checked={alertOnDetection}
          disabled={locked}
          onChange={(next): void => change({ alertOnDetection: next })}
        />
        <p className="caption text-text-muted">{t('rogueDhcp.alertHelp')}</p>

        {knownServers.length > 0 ? (
          <ul className="stack-sm" data-testid="rogue-dhcp-known">
            {knownServers.map(({ address: ip, hardwareAddresses }) => (
              <li key={ip} className={ROW}>
                <div>
                  <p className="body-small text-text-primary">{ip}</p>
                  <p className="caption text-text-muted">
                    {hardwareAddresses.length > 0
                      ? hardwareAddresses.join(', ')
                      : t('rogueDhcp.addressOnly')}
                  </p>
                </div>
                {canWrite ? (
                  <Button
                    variant="destructive"
                    size="sm"
                    onClick={(): void =>
                      change({ knownServers: knownServers.filter((known) => known.address !== ip) })
                    }
                    disabled={locked}
                    aria-label={t('rogueDhcp.removeServerNamed', { ip })}
                  >
                    {t('rogueDhcp.removeServer')}
                  </Button>
                ) : null}
              </li>
            ))}
          </ul>
        ) : (
          <p className="caption text-text-muted">{t('rogueDhcp.noServers')}</p>
        )}

        {canWrite ? (
          <>
            <FormField id="rogue-dhcp-server" label={t('rogueDhcp.server')} error={serverError}>
              {(control) => (
                <Input
                  {...control}
                  type="text"
                  value={server}
                  disabled={locked}
                  placeholder="192.0.2.1"
                  onChange={(event): void => {
                    setServer(event.target.value);
                    setServerError(null);
                  }}
                />
              )}
            </FormField>
            <FormField
              id="rogue-dhcp-hardware"
              label={t('rogueDhcp.hardware')}
              hint={t('rogueDhcp.hardwareHelp')}
              error={hardwareError}
            >
              {(control) => (
                <Input
                  {...control}
                  type="text"
                  value={hardware}
                  disabled={locked}
                  placeholder="02:00:5e:10:00:01"
                  onChange={(event): void => {
                    setHardware(event.target.value);
                    setHardwareError(null);
                  }}
                />
              )}
            </FormField>
            <Button variant="secondary" onClick={addServer} disabled={locked} className="w-full">
              {t('rogueDhcp.addServer')}
            </Button>
            {undecidedServers.length > 0 ? (
              <Alert tone="warning" data-testid="rogue-dhcp-undecided">
                {t('rogueDhcp.undecided', { ip: undecidedServers.join(', ') })}
              </Alert>
            ) : null}
            <ApiActionError error={action.error} data-testid="rogue-dhcp-action-error" />
            <Button
              variant="primary"
              onClick={(): void => void save()}
              disabled={locked || draft === null || undecidedServers.length > 0}
              loading={isPending}
              className="w-full"
              data-testid="rogue-dhcp-save"
            >
              {t('rogueDhcp.save')}
            </Button>
          </>
        ) : null}
      </div>
    </CollapsibleSection>
  );
}
