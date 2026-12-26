/**
 * PollingTargetsPage — List + detail.
 *
 * Operator-facing CRUD over /api/v1/polling-targets. Targets are the records:
 * the list carries identity, address and the last poll; the detail pane
 * carries the full configuration and the collector chain that runs against it.
 *
 * This is the entry point for the V1.0 NMS workflow:
 *   1. Operator adds a target here.
 *   2. snmp-poller dispatches its collector chain.
 *   3. Topology reconcilers fold observations into the fat-Node graph.
 *   4. Alert pipelines emit on transitions.
 *   5. Operator sees the device + edges on the topology page and
 *      acts on alerts as they arrive.
 */

import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { DataTable, type DataTableColumn } from '@mustardseednetworks/ui-shared/DataTable';
import { EmptyState } from '@mustardseednetworks/ui-shared/EmptyState';
import { SearchInput } from '@mustardseednetworks/ui-shared/SearchInput';
import { StatusPill } from '@mustardseednetworks/ui-shared/StatusPill';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { useTableLabels } from '@mustardseednetworks/ui-shared/useTableLabels';
import type { TFunction } from 'i18next';
import { KeyRound, Plus } from 'lucide-react';
import { type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../contexts/RoleContext';
import { type UsePollingTargetsResult, usePollingTargets } from '../hooks/usePollingTargets';
import { useUpgradeHint } from '../hooks/useUpgradeHint';
import type { PollingTargetResponse } from '../types/generated/polling-target-response';
import {
  DetailEmpty,
  DetailFacts,
  DetailPane,
  FilterChip,
  ListDetail,
  RecordPane,
  RecordRow,
  type RecordState,
} from '../ui/ListDetail';
import { CredentialsManager } from './pollingTargets/CredentialsManager';
import { MibBrowser } from './pollingTargets/MibBrowser';
import { emptyInput, TargetForm, targetToInput } from './pollingTargets/TargetForm';

type Facet = 'all' | 'failing' | 'paused' | 'resting';

function rests(target: PollingTargetResponse): boolean {
  return target.enabled && Boolean(target.rest);
}

/**
 * A target that is not enabled is not being polled, so its health is not
 * merely fine — it is unmeasured, and says so rather than showing green.
 * A target that has never completed a poll, or that rests, is in the same position. A partial
 * poll — some collectors answered, some did not — is a warning, not a failure.
 * One whose address Seed cannot poll is a failure even while it is paused.
 */
function targetState(target: PollingTargetResponse, unlicensed: boolean): RecordState {
  if (!target.addressUsable) {
    return 'crit';
  }
  if (!target.enabled || target.rest || unlicensed) {
    return 'unknown';
  }
  if (!target.lastPolledAt) {
    return 'unknown';
  }
  if (target.lastStatus === 'ok') {
    return 'ok';
  }
  return target.lastStatus === 'partial' ? 'warn' : 'crit';
}

/** The figure worth seeing without selecting the row: when it last succeeded. */
function lastPollFigure(target: PollingTargetResponse, locale: string): string {
  if (!target.lastPolledAt) {
    return '—';
  }
  return new Date(target.lastPolledAt).toLocaleTimeString(locale);
}

function matchesFacet(target: PollingTargetResponse, facet: Facet, unlicensed: boolean): boolean {
  if (facet === 'failing') {
    return targetState(target, unlicensed) === 'crit';
  }
  if (facet === 'paused') {
    return !target.enabled;
  }
  if (facet === 'resting') {
    return rests(target);
  }
  return true;
}

export function PollingTargetsPage(): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const locale = useLocale();
  const { canWrite } = useRole();
  const upgradeHint = useUpgradeHint('Starter');
  const {
    targets,
    license,
    loading,
    error,
    create,
    update,
    remove,
    removeElsewhere,
    askEverywhere,
    poll,
    walk,
  } = usePollingTargets();
  const [editing, setEditing] = useState<PollingTargetResponse | null>(null);
  const [showCreate, setShowCreate] = useState<boolean>(false);
  const [showCredentials, setShowCredentials] = useState<boolean>(false);
  const [deleting, setDeleting] = useState<PollingTargetResponse | null>(null);
  const [deletingElsewhere, setDeletingElsewhere] = useState<string[]>([]);
  const [asking, setAsking] = useState<PollingTargetResponse | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [facet, setFacet] = useState<Facet>('all');
  const [query, setQuery] = useState('');
  const [testing, setTesting] = useState<boolean>(false);
  const [testError, setTestError] = useState<{ id: string; reason: string } | null>(null);

  const needle = query.trim().toLowerCase();
  const shown = targets.filter(
    (target) =>
      matchesFacet(target, facet, license.needed) &&
      (!needle ||
        target.name.toLowerCase().includes(needle) ||
        target.ipAddress.toLowerCase().includes(needle)),
  );
  const selected = shown.find((target) => target.id === selectedId) ?? shown[0] ?? null;

  const noneYet = license.needed
    ? t('pollingTargets.noTargetsUnpolled')
    : t('pollingTargets.noTargets');
  const emptyLabel = targets.length === 0 ? noneYet : t('pollingTargets.noMatch');

  // Not the paused ones: a scan there would add the device again, enabled.
  const elsewhere = targets
    .filter((target) => target.enabled && target.rest === 'elsewhere')
    .map(({ id }) => id);

  const act = async (action: Promise<void>): Promise<void> => {
    setActionError(null);
    await action.catch((err: unknown) => {
      setActionError(err instanceof Error ? err.message : String(err));
    });
  };

  // The whole /polling-targets collection is minRole: op, so for a viewer add,
  // edit and delete could only 403 (#1254). The list and detail stay readable:
  // writeGated passes GET for every role.
  const readOnlyReason = canWrite ? undefined : t('pollingTargets.readOnly');
  const licenseReason = license.needed
    ? `${t('pollingTargets.needsLicense')} ${upgradeHint}`
    : undefined;
  const testBlocked =
    readOnlyReason ?? licenseReason ?? (selected ? restLabel(selected, t) : undefined);

  // A poll that ran and failed is a result, shown in the target's own status;
  // testError is only for a poll that could not run at all.
  const testTarget = async (id: string): Promise<void> => {
    setTesting(true);
    setTestError(null);
    await poll(id).catch((err: unknown) => {
      setTestError({ id, reason: err instanceof Error ? err.message : String(err) });
    });
    setTesting(false);
  };

  return (
    <>
      {error ? <Alert tone="error">{error}</Alert> : null}
      {actionError ? <Alert tone="error">{actionError}</Alert> : null}
      <LicenseAlerts license={license} upgradeHint={upgradeHint} />

      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-text-secondary">
          {loading
            ? t('common:status.loading')
            : t('pollingTargets.targetCount', { count: targets.length })}
        </p>
        <div className="flex flex-wrap gap-2">
          {elsewhere.length > 0 ? (
            <Button
              disabled={Boolean(readOnlyReason)}
              disabledReason={readOnlyReason}
              onClick={(): void => setDeletingElsewhere(elsewhere)}
              data-testid="targets-delete-elsewhere"
            >
              {t('pollingTargets.deleteElsewhere', { count: elsewhere.length })}
            </Button>
          ) : null}
          <Button
            icon={<KeyRound className="h-4 w-4" />}
            onClick={(): void => setShowCredentials(true)}
            data-testid="credentials-manage"
          >
            {t('pollingTargets.credentials.manage')}
          </Button>
          <Button
            variant="primary"
            icon={<Plus className="h-4 w-4" />}
            disabled={Boolean(readOnlyReason)}
            disabledReason={readOnlyReason}
            onClick={(): void => setShowCreate(true)}
            data-testid="target-add"
          >
            {t('pollingTargets.addTarget')}
          </Button>
        </div>
      </div>

      <ListDetail>
        <RecordPane
          filter={
            <SearchInput
              value={query}
              onValueChange={setQuery}
              placeholder={t('pollingTargets.filterPlaceholder', { count: targets.length })}
              label={t('pollingTargets.filterLabel')}
              clearLabel={t('common:buttons.clear')}
              className="max-w-none"
            />
          }
          chips={
            <>
              <FilterChip
                label={t('pollingTargets.facetAll')}
                count={targets.length}
                active={facet === 'all'}
                onClick={(): void => setFacet('all')}
              />
              <FilterChip
                label={t('pollingTargets.facetFailing')}
                count={
                  targets.filter((target) => targetState(target, license.needed) === 'crit').length
                }
                active={facet === 'failing'}
                onClick={(): void => setFacet('failing')}
              />
              <FilterChip
                label={t('pollingTargets.facetPaused')}
                count={targets.filter((target) => !target.enabled).length}
                active={facet === 'paused'}
                onClick={(): void => setFacet('paused')}
              />
              <FilterChip
                label={t('pollingTargets.facetResting')}
                count={targets.filter(rests).length}
                active={facet === 'resting'}
                onClick={(): void => setFacet('resting')}
              />
            </>
          }
          empty={emptyLabel}
        >
          {shown.map((target) => (
            <RecordRow
              key={target.id}
              data-testid={`target-row-${target.id}`}
              name={target.name}
              meta={`${target.ipAddress} · SNMP ${target.snmpVersion}`}
              value={lastPollFigure(target, locale)}
              state={targetState(target, license.needed)}
              selected={selected?.id === target.id}
              onSelect={(): void => setSelectedId(target.id)}
            />
          ))}
        </RecordPane>

        {selected ? (
          <DetailPane
            eyebrow={t('pollingTargets.selectedTarget')}
            title={selected.name}
            meta={[
              selected.ipAddress,
              `SNMP ${selected.snmpVersion}`,
              ...(license.needed
                ? []
                : [t('pollingTargets.everySeconds', { seconds: selected.pollIntervalSeconds })]),
            ].join(' · ')}
            status={<TargetStatus target={selected} unlicensed={license.needed} />}
            actions={
              <>
                {selected.rest && selected.rest !== 'superseded' ? (
                  <Button
                    disabled={Boolean(readOnlyReason)}
                    disabledReason={readOnlyReason}
                    onClick={(): void => setAsking(selected)}
                    data-testid="target-ask-everywhere"
                  >
                    {t('pollingTargets.askEverywhere')}
                  </Button>
                ) : null}
                <Button
                  disabled={Boolean(testBlocked) || testing}
                  disabledReason={testBlocked}
                  title={t('pollingTargets.testTargetHint')}
                  onClick={(): void => {
                    void testTarget(selected.id);
                  }}
                  data-testid="target-test"
                >
                  {testing ? t('pollingTargets.testTargetRunning') : t('pollingTargets.testTarget')}
                </Button>
                <Button
                  disabled={Boolean(readOnlyReason)}
                  disabledReason={readOnlyReason}
                  onClick={(): void => setEditing(selected)}
                  data-testid="target-edit"
                >
                  {t('common:buttons.edit')}
                </Button>
                <Button
                  variant="destructive"
                  disabled={Boolean(readOnlyReason)}
                  disabledReason={readOnlyReason}
                  onClick={(): void => setDeleting(selected)}
                  data-testid="target-delete"
                >
                  {t('common:buttons.delete')}
                </Button>
              </>
            }
          >
            {selected.addressUsable ? null : (
              <div data-testid="target-address-unusable">
                <Alert tone="error">
                  {t('pollingTargets.addressUnusableDetail', { address: selected.ipAddress })}
                </Alert>
              </div>
            )}
            <TargetHint rest={selected.rest} unlicensed={license.needed} />
            <PollFacts target={selected} unlicensed={license.needed} />
            {testError?.id === selected.id ? (
              <div data-testid="target-test-error">
                <Alert tone="error">
                  {t('pollingTargets.testTargetFailed', { reason: testError.reason })}
                </Alert>
              </div>
            ) : null}
            <CollectorChain chain={selected.collectorChain} />
            <MibBrowser
              key={selected.id}
              walk={(oid): ReturnType<typeof walk> => walk(selected.id, oid)}
              disabledReason={canWrite ? restLabel(selected, t) : t('pollingTargets.mibReadOnly')}
            />
          </DetailPane>
        ) : (
          <DetailEmpty>
            {targets.length === 0
              ? t('pollingTargets.emptyAddPrompt')
              : t('pollingTargets.emptySelectPrompt')}
          </DetailEmpty>
        )}
      </ListDetail>

      {showCreate ? (
        <TargetForm
          mode="create"
          initial={emptyInput()}
          onCancel={(): void => setShowCreate(false)}
          onSubmit={async (input): Promise<void> => {
            await create(input);
            setShowCreate(false);
          }}
        />
      ) : null}

      {editing ? (
        <TargetForm
          mode="edit"
          initial={targetToInput(editing)}
          onCancel={(): void => setEditing(null)}
          onSubmit={async (input): Promise<void> => {
            await update(editing.id, input);
            setEditing(null);
          }}
        />
      ) : null}

      {showCredentials ? (
        <CredentialsManager canWrite={canWrite} onClose={(): void => setShowCredentials(false)} />
      ) : null}

      <ConfirmDialog
        open={deleting !== null}
        title={t('pollingTargets.confirmDelete', { name: deleting?.name ?? '' })}
        message={t('pollingTargets.deleteMessage')}
        confirmLabel={t('common:buttons.delete')}
        cancelLabel={t('common:buttons.cancel')}
        closeLabel={t('common:buttons.close')}
        onConfirm={(): void => {
          if (deleting) {
            void remove(deleting.id);
            setSelectedId(null);
          }
          setDeleting(null);
        }}
        onCancel={(): void => setDeleting(null)}
      />

      <ConfirmDialog
        open={deletingElsewhere.length > 0}
        title={t('pollingTargets.confirmDeleteElsewhere', { count: deletingElsewhere.length })}
        message={t('pollingTargets.deleteElsewhereMessage')}
        confirmLabel={t('common:buttons.delete')}
        cancelLabel={t('common:buttons.cancel')}
        closeLabel={t('common:buttons.close')}
        onConfirm={(): void => {
          void act(removeElsewhere(deletingElsewhere));
          setDeletingElsewhere([]);
        }}
        onCancel={(): void => setDeletingElsewhere([])}
      />

      <ConfirmDialog
        open={asking !== null}
        variant="primary"
        title={t('pollingTargets.askEverywhereTitle', { ip: asking?.ipAddress ?? '' })}
        message={t('pollingTargets.askEverywhereMessage')}
        confirmLabel={t('pollingTargets.askEverywhere')}
        cancelLabel={t('common:buttons.cancel')}
        closeLabel={t('common:buttons.close')}
        onConfirm={(): void => {
          if (asking) {
            void act(askEverywhere(asking.id));
          }
          setAsking(null);
        }}
        onCancel={(): void => setAsking(null)}
      />
    </>
  );
}

/** What the license keeps from being polled. */
function LicenseAlerts({
  license,
  upgradeHint,
}: {
  license: UsePollingTargetsResult['license'];
  upgradeHint: string;
}): JSX.Element {
  const { t } = useTranslation('pages');
  return (
    <>
      {license.needed ? (
        <div data-testid="polling-needs-license">
          <Alert tone="info">
            {t('pollingTargets.needsLicense')} {upgradeHint}
          </Alert>
        </div>
      ) : null}
      {license.pastLimit > 0 ? (
        <div data-testid="targets-past-limit">
          <Alert tone="warning">
            {t('pollingTargets.pastLimit', { count: license.pastLimit, limit: license.limit })}
          </Alert>
        </div>
      ) : null}
    </>
  );
}

function PollFacts({
  target,
  unlicensed,
}: {
  target: PollingTargetResponse;
  unlicensed: boolean;
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const locale = useLocale();
  return (
    <DetailFacts
      items={[
        ...(unlicensed
          ? []
          : [
              {
                label: t('pollingTargets.labelInterval'),
                value: `${target.pollIntervalSeconds}s`,
              },
            ]),
        {
          label: t('pollingTargets.labelEnabled'),
          value: target.enabled ? t('common:status.yes') : t('common:status.no'),
        },
        {
          label: t('pollingTargets.labelLastPoll'),
          value: target.lastPolledAt
            ? new Date(target.lastPolledAt).toLocaleString(locale)
            : t('common:status.never'),
        },
        {
          label: t('pollingTargets.labelLastSuccess'),
          testId: 'target-last-success',
          value: target.lastSuccessAt
            ? new Date(target.lastSuccessAt).toLocaleString(locale)
            : t('common:status.never'),
        },
        {
          label: t('pollingTargets.labelLastStatus'),
          testId: 'target-last-status',
          value: target.lastError || target.lastStatus || '—',
          prose: Boolean(target.lastError),
        },
      ]}
    />
  );
}

const REST_LABEL = {
  elsewhere: 'pollingTargets.rest.elsewhere',
  router: 'pollingTargets.rest.router',
  superseded: 'pollingTargets.rest.superseded',
  undecided: 'pollingTargets.rest.undecided',
  unheard: 'pollingTargets.rest.unheard',
  unmatched: 'pollingTargets.rest.unmatched',
} as const satisfies Record<NonNullable<PollingTargetResponse['rest']>, string>;

function restLabel(
  target: PollingTargetResponse,
  t: TFunction<['pages', 'common']>,
): string | undefined {
  return target.rest ? t(REST_LABEL[target.rest]) : undefined;
}

function unpolledLabel(
  target: PollingTargetResponse,
  unlicensed: boolean,
  t: TFunction<['pages', 'common']>,
): string {
  if (!target.enabled) {
    return t('pollingTargets.pollingPaused');
  }
  if (unlicensed) {
    return t('pollingTargets.needsLicenseShort');
  }
  return restLabel(target, t) ?? t('pollingTargets.noPollYet');
}

/** What a test asks, or what becomes of a target of another network. */
function TargetHint({
  rest,
  unlicensed,
}: Pick<PollingTargetResponse, 'rest'> & { unlicensed: boolean }): JSX.Element | null {
  const { t } = useTranslation('pages');
  if (rest !== 'elsewhere' && (rest || unlicensed)) {
    return null;
  }
  return (
    <p className="text-xs text-text-muted">
      {t(rest ? 'pollingTargets.restElsewhereHint' : 'pollingTargets.testTargetAsks')}
    </p>
  );
}

/** The record's own state, spelled out rather than left to the colour bar. */
function TargetStatus({
  target,
  unlicensed,
}: {
  target: PollingTargetResponse;
  unlicensed: boolean;
}): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const state = targetState(target, unlicensed);
  if (!target.addressUsable) {
    return <StatusPill tone="error" label={t('pollingTargets.addressUnusable')} />;
  }
  if (state === 'crit') {
    return (
      <StatusPill tone="error" label={target.lastError || t('pollingTargets.lastPollFailed')} />
    );
  }
  if (state === 'warn') {
    return (
      <StatusPill tone="warning" label={target.lastError || t('pollingTargets.lastPollPartial')} />
    );
  }
  if (state === 'unknown') {
    return <StatusPill tone="unknown" label={unpolledLabel(target, unlicensed, t)} />;
  }
  return <StatusPill tone="success" label={t('pollingTargets.pollingNormally')} />;
}

interface ChainStep {
  position: number;
  collector: string;
}

/** The collector chain is the sub-table the archetype calls for. */
function CollectorChain({ chain }: { chain: string[] }): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const labels = useTableLabels<ChainStep>({ loading: t('common:status.loading') });
  const steps = chain.map((collector, index) => ({ position: index + 1, collector }));
  const columns: DataTableColumn<ChainStep>[] = [
    {
      key: 'position',
      header: t('pollingTargets.columnOrder'),
      cell: (step) => <span className="figure text-text-muted">{step.position}</span>,
      sortValue: (step) => step.position,
    },
    {
      key: 'collector',
      header: t('pollingTargets.columnCollector'),
      cell: (step) => <span className="figure text-text-primary">{step.collector}</span>,
      sortValue: (step) => step.collector,
    },
  ];
  return (
    <div className="space-y-1">
      <p className="kicker">{t('pollingTargets.collectorChain')}</p>
      <DataTable
        rows={steps}
        columns={columns}
        getRowKey={(step) => step.collector}
        caption={t('pollingTargets.collectorChain')}
        labels={labels}
        empty={<EmptyState title={t('pollingTargets.defaultChain')} />}
      />
    </div>
  );
}
