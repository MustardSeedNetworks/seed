/**
 * WindowsInventoryPage: the Windows hosts Seed reads over WinRM and what each
 * one runs (P-D11, seed#3515). The first collection of a host records its
 * listener certificate and reads nothing until an operator confirms it.
 */

import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { SearchInput } from '@mustardseednetworks/ui-shared/SearchInput';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { WindowsInventoryPreview } from '../components/previews/WindowsInventoryPreview';
import { ApiActionError, useApiActionError } from '../components/ui/ApiActionError';
import { GatedPreview } from '../components/ui/GatedPreview';
import { useRole } from '../contexts/RoleContext';
import type { JobRunState } from '../hooks/useJobRun';
import {
  type CollectionResult,
  deleteWindowsHost,
  useCollection,
  useHostInventory,
  useReloadWindowsInventory,
  useWindowsHosts,
} from '../hooks/useWindowsInventory';
import type { WMITargetResponse } from '../types/generated/wmi-target-response';
import {
  DetailEmpty,
  DetailPane,
  ListDetail,
  RecordPane,
  RecordRow,
  type RecordState,
} from '../ui/ListDetail';
import { HostCertificate } from './windowsInventory/HostCertificate';
import { HostForm } from './windowsInventory/HostForm';
import { InventoryView } from './windowsInventory/InventoryView';

export function WindowsInventoryPage(): JSX.Element {
  return (
    <GatedPreview feature="server_monitoring" preview={<WindowsInventoryPreview />}>
      <WindowsInventoryBody />
    </GatedPreview>
  );
}

function hostState(host: WMITargetResponse): RecordState {
  if (!host.lastStatus) {
    return 'unknown';
  }
  if (host.lastStatus === 'ok') {
    return 'ok';
  }
  return host.lastStatus === 'cert_unconfirmed' ? 'warn' : 'crit';
}

function WindowsInventoryBody(): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const { canWrite } = useRole();
  const { data, error } = useWindowsHosts();
  const reload = useReloadWindowsInventory();
  const { run, start } = useCollection();
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [editing, setEditing] = useState<{ host?: WMITargetResponse } | null>(null);
  const [removing, setRemoving] = useState<WMITargetResponse | null>(null);
  const action = useApiActionError([selectedId, editing]);

  const hosts = data?.targets ?? [];
  const needle = query.trim().toLowerCase();
  const shown = hosts.filter(
    (host) => host.name.toLowerCase().includes(needle) || host.host.toLowerCase().includes(needle),
  );
  const selected = shown.find((host) => host.id === selectedId) ?? shown[0] ?? null;
  const running = run.kind === 'running';

  const remove = async (host: WMITargetResponse): Promise<void> => {
    setRemoving(null);
    const result = await action.run(() => deleteWindowsHost(host.id));
    if (result.ok) {
      reload();
    }
  };

  return (
    <>
      {error ? (
        <Alert tone="error">{t('windowsInventory.loadFailed', { reason: error.message })}</Alert>
      ) : null}
      <ApiActionError error={action.error} />
      <div className="flex flex-wrap items-center gap-3">
        <p className="min-w-0 flex-1 text-sm text-text-secondary">
          {data
            ? t('windowsInventory.hostCount', { count: hosts.length })
            : error
              ? null
              : t('common:status.loading')}
        </p>
        {canWrite ? (
          <>
            <Button
              data-testid="windows-collect-all"
              size="sm"
              disabled={running || hosts.length === 0}
              onClick={(): void => void start()}
            >
              {t('windowsInventory.collectAll')}
            </Button>
            <Button
              data-testid="windows-host-add"
              variant="primary"
              size="sm"
              onClick={(): void => setEditing({})}
            >
              {t('windowsInventory.addHost')}
            </Button>
          </>
        ) : null}
      </div>
      <CollectionStatus run={run} />

      <ListDetail>
        <RecordPane
          filter={
            <SearchInput
              value={query}
              onValueChange={setQuery}
              placeholder={t('windowsInventory.filterPlaceholder')}
              label={t('windowsInventory.filterPlaceholder')}
              clearLabel={t('common:buttons.clear')}
              className="max-w-none"
            />
          }
          empty={hosts.length === 0 ? t('windowsInventory.noHosts') : t('windowsInventory.noMatch')}
        >
          {shown.map((host) => (
            <RecordRow
              key={host.id}
              data-testid={`windows-host-${host.id}`}
              name={host.name}
              nameKind="prose"
              meta={`${host.host}:${host.port}`}
              value={t(`windowsInventory.status.${host.lastStatus ?? 'never'}`)}
              state={hostState(host)}
              selected={selected?.id === host.id}
              onSelect={(): void => setSelectedId(host.id)}
            />
          ))}
        </RecordPane>
        {selected ? (
          <HostDetail
            key={selected.id}
            host={selected}
            running={running}
            onCollect={(): void => void start([selected.id])}
            onEdit={(): void => setEditing({ host: selected })}
            onRemove={(): void => setRemoving(selected)}
            onChanged={reload}
          />
        ) : (
          <DetailEmpty>{t('windowsInventory.emptyPrompt')}</DetailEmpty>
        )}
      </ListDetail>

      {editing ? (
        <HostForm
          {...(editing.host ? { host: editing.host } : {})}
          onSaved={(saved): void => {
            setEditing(null);
            setSelectedId(saved.id);
            reload();
          }}
          onCancel={(): void => setEditing(null)}
        />
      ) : null}
      <ConfirmDialog
        open={removing !== null}
        title={t('windowsInventory.removeTitle', { name: removing?.name ?? '' })}
        message={t('windowsInventory.removeMessage')}
        confirmLabel={t('windowsInventory.remove')}
        cancelLabel={t('common:buttons.cancel')}
        closeLabel={t('common:buttons.close')}
        onConfirm={(): void => {
          if (removing) {
            void remove(removing);
          }
        }}
        onCancel={(): void => setRemoving(null)}
      />
    </>
  );
}

function CollectionStatus({ run }: { run: JobRunState<CollectionResult> }): JSX.Element | null {
  const { t } = useTranslation('pages');
  if (run.kind === 'idle') {
    return null;
  }
  if (run.kind === 'failed') {
    return <ApiActionError data-testid="windows-collect-status" error={run.error} />;
  }
  return (
    <div data-testid="windows-collect-status">
      {run.kind === 'running' ? (
        <Alert tone="info">{t('windowsInventory.collecting')}</Alert>
      ) : (
        <Alert tone={run.result.failed > 0 ? 'warning' : 'success'}>
          {t('windowsInventory.collectionDone', {
            succeeded: run.result.succeeded,
            failed: run.result.failed,
          })}
        </Alert>
      )}
    </div>
  );
}

function HostDetail({
  host,
  running,
  onCollect,
  onEdit,
  onRemove,
  onChanged,
}: {
  host: WMITargetResponse;
  running: boolean;
  onCollect: () => void;
  onEdit: () => void;
  onRemove: () => void;
  onChanged: () => void;
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const locale = useLocale();
  const { canWrite } = useRole();
  const { data, error } = useHostInventory(host.id);
  // An unconfirmed certificate has its own prompt below, with the fingerprint.
  const failure =
    host.lastStatus === 'ok' || host.lastStatus === 'cert_unconfirmed'
      ? undefined
      : host.lastStatus;

  return (
    <DetailPane
      eyebrow={t('windowsInventory.selectedHost')}
      title={host.name}
      meta={`${host.host}:${host.port}`}
    >
      {canWrite ? (
        <div className="flex flex-wrap gap-2">
          <Button data-testid="windows-collect" size="sm" disabled={running} onClick={onCollect}>
            {t('windowsInventory.collect')}
          </Button>
          <Button data-testid="windows-host-edit" size="sm" onClick={onEdit}>
            {t('windowsInventory.edit')}
          </Button>
          <Button
            data-testid="windows-host-remove"
            variant="destructive"
            size="sm"
            onClick={onRemove}
          >
            {t('windowsInventory.remove')}
          </Button>
        </div>
      ) : null}
      {failure ? (
        <div data-testid="windows-last-error">
          <Alert tone="error">
            {t('windowsInventory.lastFailed', {
              time: host.lastAttemptAt ? new Date(host.lastAttemptAt).toLocaleString(locale) : '',
              status: t(`windowsInventory.status.${failure}`),
              reason: host.lastError ?? '',
            })}
          </Alert>
        </div>
      ) : null}
      <HostCertificate target={host} onChanged={onChanged} />
      {error ? (
        <Alert tone="error">
          {t('windowsInventory.inventoryFailed', { reason: error.message })}
        </Alert>
      ) : data ? (
        <InventoryView collectedAt={data.collectedAt} inventory={data.inventory} />
      ) : (
        <p data-testid="windows-inventory-none" className="text-sm text-text-secondary">
          {data === null ? t('windowsInventory.noInventory') : t('common:status.loading')}
        </p>
      )}
    </DetailPane>
  );
}
