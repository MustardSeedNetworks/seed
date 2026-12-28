/**
 * RogueDhcpSettings — turns on the detection of rogue DHCP servers, says
 * whether it runs, and lists the DHCP servers it found (D-SEED-411).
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
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../../contexts/RoleContext';
import {
  type RogueDhcpSettingsUpdate,
  useRogueDhcpConfig,
  useRogueDhcpServers,
  useRogueDhcpState,
  useSaveRogueDhcp,
} from '../../../hooks/useRogueDhcp';
import { isIPv4 } from '../../../lib/ipv4';
import { cn, layout, radius, spacing } from '../../../styles/theme';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';
import { ShieldAlert } from '../../ui/Icons';
import { ReadOnlyInfo } from './ReadOnlyInfo';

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

const ROW = cn(
  layout.flex.between,
  spacing.pad.xs,
  'bg-surface-base',
  radius.default,
  'border border-surface-border',
);

/** Forged offers can fill the detector's list with a thousand servers. */
const MAX_LISTED = 50;

/**
 * The DHCP servers the detection found since Seed started, unknown ones first.
 * That none was found is said only while it listens.
 */
function FoundServers({
  knownServers,
  onAdd,
}: {
  knownServers: string[];
  onAdd: ((ip: string) => void) | undefined;
}): JSX.Element | null {
  const { t } = useTranslation('settings');
  const locale = useLocale();
  const { data: state } = useRogueDhcpState();
  const { data } = useRogueDhcpServers();
  if (!data || (data.servers.length === 0 && !state?.running)) {
    return null;
  }
  const servers = [...data.servers].sort(
    (a, b) => Number(a.isAuthorized) - Number(b.isAuthorized) || a.ip.localeCompare(b.ip),
  );
  return (
    <div className="stack-sm">
      <p className="body-small text-text-primary">{t('rogueDhcp.found')}</p>
      {servers.length === 0 ? (
        <p className="caption text-text-muted" data-testid="rogue-dhcp-none-found">
          {t('rogueDhcp.noneFound')}
        </p>
      ) : (
        <ul className="stack-sm" data-testid="rogue-dhcp-found">
          {servers.slice(0, MAX_LISTED).map((server) => (
            <li key={server.ip} className={ROW}>
              <div>
                <p
                  className={cn(
                    'body-small',
                    server.isAuthorized ? 'text-text-primary' : 'text-status-warning',
                  )}
                >
                  {server.ip} ({server.isAuthorized ? t('rogueDhcp.known') : t('rogueDhcp.unknown')}
                  )
                </p>
                <p className="caption text-text-muted">
                  {t('rogueDhcp.lastSeen', {
                    mac: server.mac,
                    time: new Date(server.lastSeen).toLocaleString(locale),
                  })}
                </p>
              </div>
              {onAdd && !server.isAuthorized && !knownServers.includes(server.ip) ? (
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={(): void => onAdd(server.ip)}
                  aria-label={t('rogueDhcp.allowServerNamed', { ip: server.ip })}
                >
                  {t('rogueDhcp.allowServer')}
                </Button>
              ) : null}
            </li>
          ))}
          {servers.length > MAX_LISTED ? (
            <li className="caption text-text-muted">
              {t('rogueDhcp.moreFound', { count: servers.length - MAX_LISTED })}
            </li>
          ) : null}
        </ul>
      )}
    </div>
  );
}

export function RogueDhcpSettings(): JSX.Element {
  const { t } = useTranslation('settings');
  const { canWrite } = useRole();
  const config = useRogueDhcpConfig();
  const { mutateAsync, isPending } = useSaveRogueDhcp();
  const [draft, setDraft] = useState<RogueDhcpSettingsUpdate | null>(null);
  const [server, setServer] = useState('');
  const [serverError, setServerError] = useState<string | null>(null);
  const action = useApiActionError([draft]);

  const saved = config.data;
  const { enabled, knownServers, alertOnDetection } = draft ??
    saved ?? { enabled: false, knownServers: [], alertOnDetection: false };
  const change = (next: Partial<RogueDhcpSettingsUpdate>): void =>
    setDraft({ enabled, knownServers, alertOnDetection, ...next });

  const locked = !canWrite || !saved || isPending;
  const readOnlyReason = canWrite ? undefined : t('rogueDhcp.readOnly');

  const addServer = (): void => {
    const ip = server.trim();
    if (!isIPv4(ip)) {
      setServerError(t('rogueDhcp.invalidServer'));
      return;
    }
    if (knownServers.includes(ip)) {
      setServerError(t('rogueDhcp.duplicateServer'));
      return;
    }
    change({ knownServers: [...knownServers, ip] });
    setServer('');
  };

  const save = async (): Promise<void> => {
    const outcome = await action.run(() =>
      mutateAsync({ enabled, knownServers, alertOnDetection }),
    );
    if (outcome.ok) {
      setDraft(null);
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
        <FoundServers
          knownServers={knownServers}
          onAdd={locked ? undefined : (ip): void => change({ knownServers: [...knownServers, ip] })}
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
            {knownServers.map((ip) => (
              <li key={ip} className={ROW}>
                <span className="body-small text-text-primary">{ip}</span>
                {canWrite ? (
                  <Button
                    variant="destructive"
                    size="sm"
                    onClick={(): void =>
                      change({ knownServers: knownServers.filter((known) => known !== ip) })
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
            <Button variant="secondary" onClick={addServer} disabled={locked} className="w-full">
              {t('rogueDhcp.addServer')}
            </Button>
            <ApiActionError error={action.error} data-testid="rogue-dhcp-action-error" />
            <Button
              variant="primary"
              onClick={(): void => void save()}
              disabled={locked || draft === null}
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
