/**
 * InterfacesSettings: which interfaces' link Seed watches beside the one in
 * use, and what it saw (D-SEED-377). The choice is among the interfaces this
 * computer has; a chosen one that is unplugged stays on the list. How many the
 * license allows is the daemon's to say: it refuses, and the refusal shows here.
 */

import { Checkbox } from '@mustardseednetworks/ui-shared/Checkbox';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../../contexts/RoleContext';
import {
  useInterfaceList,
  useMonitoredInterfaces,
  useSetMonitored,
} from '../../../hooks/useMonitoredInterfaces';
import type { MonitoredInterface } from '../../../types/generated/monitored-interfaces-response';
import { ApiActionError } from '../../ui/ApiActionError';
import { Wifi } from '../../ui/Icons';

export function InterfacesSettings(): JSX.Element {
  const { t } = useTranslation('settings');
  const { canWrite } = useRole();
  return (
    <CollapsibleSection
      readOnlyReason={canWrite ? undefined : t('common.readOnly')}
      title={
        <div className="inline-flex items-center gap-compact">
          <Wifi className="w-4 h-4" />
          <span>{t('interfaces.title')}</span>
        </div>
      }
      defaultOpen={false}
      data-testid="interfaces-settings"
    >
      <WatchedInterfaces />
    </CollapsibleSection>
  );
}

interface Row {
  name: string;
  label: string;
  watched: MonitoredInterface | undefined;
}

function WatchedInterfaces(): JSX.Element {
  const { t } = useTranslation(['settings', 'common']);
  const available = useInterfaceList();
  const monitored = useMonitoredInterfaces();
  const { error, setMonitored } = useSetMonitored();
  const [saving, setSaving] = useState(false);

  const toggle = async (name: string, watched: boolean): Promise<void> => {
    setSaving(true);
    await setMonitored(name, watched);
    setSaving(false);
  };

  const failed = available.isError || monitored.isError;
  const list = monitored.data?.interfaces ?? [];
  const rows = (wireless: boolean): Row[] => {
    const here = (wireless ? available.data?.wifi : available.data?.ethernet) ?? [];
    return [
      ...here.map(({ name, friendlyName }) => ({
        name,
        // Some of the daemon's names have the system's in them: "Wi-Fi (en0)".
        label: friendlyName?.includes(name)
          ? friendlyName
          : friendlyName
            ? `${friendlyName} (${name})`
            : name,
        watched: list.find((entry) => entry.name === name),
      })),
      ...list
        .filter((e) => e.wireless === wireless && !here.some(({ name }) => name === e.name))
        .map((entry) => ({ name: entry.name, label: entry.name, watched: entry })),
    ];
  };

  return (
    <div className="stack-sm" data-testid="interfaces-settings-section">
      <p className="text-sm text-text-secondary">{t('settings:interfaces.description')}</p>
      {failed ? (
        <p role="alert" className="text-sm text-status-error">
          {t('settings:interfaces.loadFailed')}
        </p>
      ) : null}
      <ApiActionError error={error} data-testid="interfaces-error" />
      {available.data && monitored.data ? (
        <>
          <InterfaceGroup kind="ethernet" rows={rows(false)} saving={saving} onToggle={toggle} />
          <InterfaceGroup kind="wifi" rows={rows(true)} saving={saving} onToggle={toggle} />
        </>
      ) : failed ? null : (
        <p className="text-sm text-text-muted">{t('common:status.loading')}</p>
      )}
    </div>
  );
}

function InterfaceGroup({
  kind,
  rows,
  saving,
  onToggle,
}: {
  kind: 'ethernet' | 'wifi';
  rows: Row[];
  saving: boolean;
  onToggle: (name: string, watched: boolean) => Promise<void>;
}): JSX.Element {
  const { t } = useTranslation('settings');
  const heading = `interfaces-${kind}-heading`;
  return (
    <section className="stack-xs" aria-labelledby={heading} data-testid={`interface-group-${kind}`}>
      <h4 id={heading} className="label">
        {t(`interfaces.${kind}`)}
      </h4>
      {rows.length === 0 ? (
        <p className="text-sm text-text-muted">{t(`interfaces.none.${kind}`)}</p>
      ) : (
        <ul className="stack-xs">
          {rows.map(({ name, label, watched }) => (
            <li key={name} data-testid={`interface-row-${name}`}>
              <Checkbox
                label={label}
                checked={watched !== undefined}
                disabled={saving}
                onChange={(checked) => void onToggle(name, checked)}
                data-testid={`watch-${name}`}
              />
              {watched ? <LinkFacts watched={watched} /> : null}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function LinkFacts({ watched }: { watched: MonitoredInterface }): JSX.Element {
  const { t } = useTranslation('settings');
  const locale = useLocale();
  const { present, inUse, needsLicense, state, since, changes, countedSince } = watched;
  const time = (value: string): string => new Date(value).toLocaleString(locale);

  const facts: string[] = [];
  if (inUse) {
    facts.push(t('interfaces.inUse'));
  }
  if (!present) {
    facts.push(t('interfaces.absent'));
  } else if (state === 'up' || state === 'down') {
    facts.push(
      since
        ? t(`interfaces.stateSince.${state}`, { time: time(since) })
        : t(`interfaces.state.${state}`),
    );
  }
  if (needsLicense) {
    facts.push(t('interfaces.needsLicense'));
  }
  if (countedSince) {
    facts.push(t('interfaces.changes', { count: changes ?? 0, time: time(countedSince) }));
  }
  return (
    <p className="ml-6 text-xs text-text-muted" data-testid={`link-${watched.name}`}>
      {facts.join(' ')}
    </p>
  );
}
