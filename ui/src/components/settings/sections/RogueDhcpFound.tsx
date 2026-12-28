/**
 * The DHCP servers the rogue detection found, and the operator's decision which
 * device may offer as a known one (D-SEED-411, D-SEED-415).
 */

import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { SegmentedControl } from '@mustardseednetworks/ui-shared/SegmentedControl';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useRogueDhcpServers, useRogueDhcpState } from '../../../hooks/useRogueDhcp';
import { isRedundantRouterMac } from '../../../lib/macAddress';
import { cn, layout, radius, spacing } from '../../../styles/theme';
import type { RogueServer } from '../../../types/generated/rogue-servers-response';
import { choiceFor, type Decisions, decide } from './knownDhcpServers';

export const ROW = cn(
  layout.flex.between,
  spacing.pad.xs,
  'bg-surface-base',
  radius.default,
  'border border-surface-border',
);

/** Forged offers can fill the detector's list with a thousand servers. */
const MAX_LISTED = 50;

/** Says for each known address with several devices that Seed cannot tell which is real. */
function SharedAddresses({ servers }: { servers: RogueServer[] }): JSX.Element | null {
  const { t } = useTranslation('settings');
  const shared = new Map<string, number>();
  for (const { ip, isShared } of servers) {
    if (isShared) {
      shared.set(ip, (shared.get(ip) ?? 0) + 1);
    }
  }
  if (shared.size === 0) {
    return null;
  }
  return (
    <Alert tone="warning" data-testid="rogue-dhcp-shared">
      {[...shared].map(([ip, count]) => (
        <p key={ip}>{t('rogueDhcp.shared', { count, ip })}</p>
      ))}
      <p>{t('rogueDhcp.sharedHelp')}</p>
    </Alert>
  );
}

/** What the saved list says about a server that offered. */
function standing(
  server: RogueServer,
  saved: Decisions['known'],
): 'known' | 'knownDevice' | 'otherDevice' | 'unknown' {
  const entry = saved.find((known) => known.address === server.ip);
  if (!entry) {
    return server.isAuthorized ? 'known' : 'unknown';
  }
  if (!server.isAuthorized) {
    return 'otherDevice';
  }
  return entry.hardwareAddresses.length > 0 ? 'knownDevice' : 'known';
}

/**
 * The DHCP servers the detection found since Seed started or changed the interface.
 * First the devices that wait for a decision, so no number of made-up servers
 * pushes them off the list, then the unknown ones.
 * That none was found is said only while it listens.
 */
export function RogueDhcpFound({
  saved,
  decisions,
  onChange,
}: {
  saved: Decisions['known'];
  decisions: Decisions;
  onChange: ((next: Decisions) => void) | undefined;
}): JSX.Element | null {
  const { t } = useTranslation('settings');
  const locale = useLocale();
  const { data: state } = useRogueDhcpState();
  const { data } = useRogueDhcpServers();
  if (!data || (data.servers.length === 0 && !state?.running)) {
    return null;
  }
  const servers = [...data.servers].sort(
    (a, b) =>
      Number(b.isShared) - Number(a.isShared) ||
      Number(a.isAuthorized) - Number(b.isAuthorized) ||
      a.ip.localeCompare(b.ip) ||
      a.mac.localeCompare(b.mac),
  );
  const { known } = decisions;
  const words = {
    known: t('rogueDhcp.known'),
    knownDevice: t('rogueDhcp.knownDevice'),
    otherDevice: t('rogueDhcp.otherDevice'),
    unknown: t('rogueDhcp.unknown'),
  };

  const choice = (server: RogueServer): JSX.Element | null => {
    if (!onChange || server.mac === '') {
      return null;
    }
    if (known.some((entry) => entry.address === server.ip)) {
      return (
        <SegmentedControl
          label={t('rogueDhcp.decide', { ip: server.ip, mac: server.mac })}
          value={choiceFor(decisions, server)}
          onChange={(value): void =>
            onChange(decide(decisions, data.servers, server, value === 'mine'))
          }
          options={[
            { value: 'mine', label: t('rogueDhcp.mine') },
            { value: 'notMine', label: t('rogueDhcp.notMine') },
          ]}
        />
      );
    }
    return (
      <Button
        variant="secondary"
        size="sm"
        onClick={(): void =>
          onChange({
            ...decisions,
            known: [...known, { address: server.ip, hardwareAddresses: [server.mac] }],
          })
        }
        aria-label={t('rogueDhcp.allowServerNamed', { ip: server.ip, mac: server.mac })}
      >
        {t('rogueDhcp.allowServer')}
      </Button>
    );
  };

  return (
    <div className="stack-sm">
      <p className="body-small text-text-primary">{t('rogueDhcp.found')}</p>
      <SharedAddresses servers={servers} />
      {servers.length === 0 ? (
        <p className="caption text-text-muted" data-testid="rogue-dhcp-none-found">
          {t('rogueDhcp.noneFound')}
        </p>
      ) : (
        <ul className="stack-sm" data-testid="rogue-dhcp-found">
          {servers.slice(0, MAX_LISTED).map((server) => (
            <li key={`${server.ip} ${server.mac}`} className={ROW}>
              <div>
                <p
                  className={cn(
                    'body-small',
                    server.isAuthorized ? 'text-text-primary' : 'text-status-warning',
                  )}
                >
                  {server.ip} ({words[standing(server, saved)]})
                </p>
                <p className="caption text-text-muted">
                  {t('rogueDhcp.lastSeen', {
                    mac: server.mac,
                    time: new Date(server.lastSeen).toLocaleString(locale),
                  })}
                </p>
                {isRedundantRouterMac(server.mac) ? (
                  <p className="caption text-text-muted">{t('rogueDhcp.redundantRouter')}</p>
                ) : null}
              </div>
              {choice(server)}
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
