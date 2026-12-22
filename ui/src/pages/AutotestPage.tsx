/**
 * AutotestPage — the one-button wired port check (seed#4132, P-E1/P-E2).
 *
 * The page runs the existing `autotest` job and shows its Report: the verdict
 * in the rollup, then each stage with its outcome, reason, readings and a fix
 * link into the HelpDrawer, then the stored records. A labelled run can be
 * re-tested, and the stages then show the previous run of the same jack and
 * asset tag beside the new one, so a fix is proved on the spot.
 *
 * Exports keep the record routes' gates: CSV and JSON are export_csv_json
 * (Starter), PDF is audit_pdf (Pro). The page adds no feature of its own.
 */

import { Button, buttonClass } from '@mustardseednetworks/ui-shared/Button';
import { DataTable, type DataTableColumn } from '@mustardseednetworks/ui-shared/DataTable';
import { EmptyState } from '@mustardseednetworks/ui-shared/EmptyState';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { StatusPill } from '@mustardseednetworks/ui-shared/StatusPill';
import type { RollupFigure } from '@mustardseednetworks/ui-shared/StatusRollup';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { useTableLabels } from '@mustardseednetworks/ui-shared/useTableLabels';
import { type FormEvent, type JSX, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiActionError } from '../components/ui/ApiActionError';
import { CheckCircle } from '../components/ui/Icons';
import { useAppContext } from '../contexts/AppContext';
import { useLicense } from '../contexts/LicenseContext';
import { useRole } from '../contexts/RoleContext';
import { useAutotest } from '../hooks/useAutotest';
import type { Spec as AutotestSpec } from '../types/generated/autotest-request';
import type { Reading, Report, StageReport } from '../types/generated/autotest-response';
import { StatusRollup } from '../ui/StatusRollup';
import { helpSectionFor } from './autotest/autotestHelp';
import {
  beforeOutcomes,
  countOutcomes,
  expectedVlanOf,
  headlineStage,
  isLabelled,
  OUTCOME_TONE,
  previousRecord,
  ROLLUP_STATE,
} from './autotest/autotestModel';

/** Reading labels the page words; any other (a cable pair, a ping target) is shown as sent. */
const KNOWN_READINGS = [
  'speed',
  'duplex',
  'autoNegotiation',
  'server',
  'address',
  'subnetMask',
  'gateway',
  'dnsServers',
  'hostname',
  'resolved',
  'timeMs',
  'source',
  'lossPercent',
  'avgMs',
  'nativeVlan',
  'voiceVlan',
  'expectedVlan',
  'ssid',
  'bssid',
  'signal',
  'snr',
  'band',
  'channel',
  'txRate',
] as const;
type KnownReading = (typeof KNOWN_READINGS)[number];

function isKnownReading(label: string): label is KnownReading {
  return KNOWN_READINGS.some((known) => known === label);
}

const exportPath = (id: string, format: 'csv' | 'json' | 'pdf'): string =>
  `/api/v1/autotest/results/${encodeURIComponent(id)}/export?format=${format}`;

function specOf(report: Report): AutotestSpec {
  const vlan = expectedVlanOf(report);
  return {
    ...(report.jackLabel ? { jackLabel: report.jackLabel } : {}),
    ...(report.assetTag ? { assetTag: report.assetTag } : {}),
    ...(vlan === undefined ? {} : { expectedVlan: vlan }),
  };
}

export function AutotestPage(): JSX.Element {
  const { t } = useTranslation(['pages', 'common']);
  const locale = useLocale();
  const { openHelp } = useAppContext();
  const { canWrite } = useRole();
  const { hasFeature } = useLicense();
  const { run, report, records, recordsError, start, cancel } = useAutotest();
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [jackLabel, setJackLabel] = useState('');
  const [assetTag, setAssetTag] = useState('');
  const [expectedVlan, setExpectedVlan] = useState('');

  const time = new Intl.DateTimeFormat(locale, {
    dateStyle: 'short',
    timeStyle: 'short',
  });
  const when = (r: Report): string => time.format(Date.parse(r.startedAt));
  const running = run.state === 'running';

  // The run this page just finished wins until another record is picked.
  const shown: Report | undefined =
    records?.find((r) => r.id === selectedId) ?? report ?? records?.[0];
  const before = shown && records ? previousRecord(records, shown) : undefined;
  const beforeByStage = before ? beforeOutcomes(before) : undefined;

  const startRun = (spec: AutotestSpec): void => {
    setSelectedId(null);
    void start(spec);
  };

  const onSubmit = (event: FormEvent<HTMLFormElement>): void => {
    event.preventDefault();
    const vlan = Number.parseInt(expectedVlan, 10);
    startRun({
      ...(jackLabel.trim() ? { jackLabel: jackLabel.trim() } : {}),
      ...(assetTag.trim() ? { assetTag: assetTag.trim() } : {}),
      ...(Number.isInteger(vlan) && vlan > 0 ? { expectedVlan: vlan } : {}),
    });
  };

  const stageName = (stage: StageReport['stage']): string => t(`autotest.stage.${stage}`);
  const reasonText = (stage: StageReport): string => t(`autotest.reason.${stage.reason}`);
  const readingLabel = (reading: Reading): string =>
    isKnownReading(reading.label) ? t(`autotest.reading.${reading.label}`) : reading.label;

  const rollup = describeRollup(shown);
  function describeRollup(r: Report | undefined): {
    headline: string;
    body: string;
    figures: RollupFigure[];
  } {
    if (!r) {
      return {
        headline: t('autotest.headline.none'),
        body: t('autotest.body.none'),
        figures: [],
      };
    }
    const counts = countOutcomes(r);
    const figures: RollupFigure[] = [
      { label: t('autotest.figures.pass'), value: String(counts.pass) },
      { label: t('autotest.figures.warn'), value: String(counts.warn) },
      { label: t('autotest.figures.fail'), value: String(counts.fail) },
      { label: t('autotest.figures.unknown'), value: String(counts.unknown) },
    ];
    if (r.verdict === 'pass') {
      return {
        headline: t('autotest.headline.pass', { interface: r.interface }),
        body: t('autotest.body.pass'),
        figures,
      };
    }
    const worst = headlineStage(r);
    if (!worst) {
      return {
        headline: t('autotest.headline.unknownNone', {
          interface: r.interface,
        }),
        body: t('autotest.body.unknown'),
        figures,
      };
    }
    const vars = { stage: stageName(worst.stage), reason: reasonText(worst) };
    return {
      headline: t(`autotest.headline.${r.verdict}`, vars),
      body: r.verdict === 'unknown' ? t('autotest.body.unknown') : t('autotest.body.finding'),
      figures,
    };
  }

  const exportLinks = shown ? (
    <div className="flex flex-wrap items-center gap-compact" data-testid="autotest-exports">
      <span className="text-xs text-text-muted">{t('autotest.exportLabel')}</span>
      {hasFeature('export_csv_json') ? (
        <>
          <a
            href={exportPath(shown.id, 'csv')}
            download={true}
            className={buttonClass('secondary', 'sm', false)}
            data-testid="autotest-export-csv"
          >
            CSV
          </a>
          <a
            href={exportPath(shown.id, 'json')}
            download={true}
            className={buttonClass('secondary', 'sm', false)}
            data-testid="autotest-export-json"
          >
            JSON
          </a>
        </>
      ) : (
        <span className="text-xs text-text-muted" data-testid="autotest-export-locked">
          {t('autotest.exportNeedsStarter')}
        </span>
      )}
      {hasFeature('export_csv_json') && hasFeature('audit_pdf') ? (
        <a
          href={exportPath(shown.id, 'pdf')}
          download={true}
          className={buttonClass('secondary', 'sm', false)}
          data-testid="autotest-export-pdf"
        >
          PDF
        </a>
      ) : hasFeature('export_csv_json') ? (
        <span className="text-xs text-text-muted" data-testid="autotest-export-pdf-locked">
          {t('autotest.exportNeedsPro')}
        </span>
      ) : null}
    </div>
  ) : null;

  const actions = canWrite ? (
    <>
      {running ? (
        <Button
          variant="secondary"
          disabled={run.jobId === ''}
          onClick={() => void cancel()}
          data-testid="autotest-cancel"
        >
          {t('autotest.cancel')}
        </Button>
      ) : null}
      {shown && isLabelled(shown) ? (
        <Button
          variant="secondary"
          loading={running}
          onClick={() => startRun(specOf(shown))}
          data-testid="autotest-retest"
        >
          {t('autotest.retest')}
        </Button>
      ) : null}
    </>
  ) : undefined;

  const labels = useTableLabels<Report>({
    loading: t('common:status.loading'),
  });
  const columns: DataTableColumn<Report>[] = [
    {
      key: 'started',
      header: t('autotest.colStarted'),
      sortValue: (r) => Date.parse(r.startedAt),
      cell: (r) => <span className="figure">{when(r)}</span>,
    },
    {
      key: 'jack',
      header: t('autotest.colJack'),
      cell: (r) => r.jackLabel || '—',
    },
    {
      key: 'asset',
      header: t('autotest.colAsset'),
      cell: (r) => r.assetTag || '—',
    },
    {
      key: 'interface',
      header: t('autotest.colInterface'),
      cell: (r) => r.interface,
    },
    {
      key: 'verdict',
      header: t('autotest.colVerdict'),
      cell: (r) => (
        <StatusPill tone={OUTCOME_TONE[r.verdict]} label={t(`autotest.outcome.${r.verdict}`)} />
      ),
    },
  ];

  return (
    <>
      <div data-testid="autotest-rollup">
        <StatusRollup
          state={shown ? ROLLUP_STATE[shown.verdict] : 'unknown'}
          headline={rollup.headline}
          body={rollup.body}
          figures={rollup.figures}
          actions={actions}
        />
      </div>

      {canWrite ? (
        <form
          onSubmit={onSubmit}
          className="grid items-start gap-4 sm:grid-cols-2 lg:grid-cols-3"
          data-testid="autotest-form"
        >
          <FormField label={t('autotest.jackLabel')} hint={t('autotest.labelsHint')}>
            {(control) => (
              <Input
                {...control}
                value={jackLabel}
                maxLength={64}
                onChange={(e) => setJackLabel(e.target.value)}
                data-testid="autotest-jack"
              />
            )}
          </FormField>
          <FormField label={t('autotest.assetTag')}>
            {(control) => (
              <Input
                {...control}
                value={assetTag}
                maxLength={64}
                onChange={(e) => setAssetTag(e.target.value)}
                data-testid="autotest-asset"
              />
            )}
          </FormField>
          <FormField label={t('autotest.expectedVlan')} hint={t('autotest.expectedVlanHint')}>
            {(control) => (
              <Input
                {...control}
                type="number"
                min={1}
                max={4094}
                value={expectedVlan}
                onChange={(e) => setExpectedVlan(e.target.value)}
                data-testid="autotest-vlan"
              />
            )}
          </FormField>
          <Button
            type="submit"
            variant="primary"
            loading={running}
            className="col-span-full justify-self-start"
            data-testid="autotest-run"
          >
            {t('autotest.run')}
          </Button>
        </form>
      ) : (
        <p className="text-sm text-text-muted" data-testid="autotest-viewer-hint">
          {t('autotest.viewerHint')}
        </p>
      )}

      {running ? (
        <p role="status" className="text-sm text-text-secondary" data-testid="autotest-progress">
          {t('autotest.progress', { percent: Math.round(run.progress * 100) })}
        </p>
      ) : null}
      {run.state === 'cancelled' ? (
        <p role="status" className="text-sm text-text-muted" data-testid="autotest-cancelled">
          {t('autotest.runCancelled')}
        </p>
      ) : null}
      {run.error ? <ApiActionError error={run.error} data-testid="autotest-run-error" /> : null}

      {shown ? (
        <section className="stack-md" aria-labelledby="autotest-stages-heading">
          <div className="flex flex-wrap items-center justify-between gap-compact">
            <h2 id="autotest-stages-heading" className="heading-3">
              {t('autotest.stagesCaption')}
              <span className="ml-2 text-sm font-normal text-text-muted">
                {t('autotest.recordOf', { when: when(shown) })}
              </span>
            </h2>
            {exportLinks}
          </div>
          {before ? (
            <p className="text-sm text-text-muted" data-testid="autotest-compared">
              {t('autotest.comparedWith', { when: when(before) })}
            </p>
          ) : null}
          <ol className="flex flex-col gap-2">
            {shown.stages.map((stage) => {
              const prior = beforeByStage?.get(stage.stage);
              return (
                <li
                  key={stage.stage}
                  data-testid={`autotest-stage-${stage.stage}`}
                  data-outcome={stage.outcome}
                  className="rounded-lg border border-hairline bg-surface-raised pad-md"
                >
                  <div className="flex flex-wrap items-center gap-compact">
                    <span className="min-w-24 font-semibold text-text-primary">
                      {stageName(stage.stage)}
                    </span>
                    {prior ? (
                      <span
                        className="flex items-center gap-1 text-xs text-text-muted"
                        data-testid={`autotest-before-${stage.stage}`}
                      >
                        {t('autotest.before')}
                        <StatusPill
                          tone={OUTCOME_TONE[prior]}
                          label={t(`autotest.outcome.${prior}`)}
                        />
                        <span aria-hidden="true">→</span>
                        {t('autotest.now')}
                      </span>
                    ) : null}
                    <StatusPill
                      tone={OUTCOME_TONE[stage.outcome]}
                      label={t(`autotest.outcome.${stage.outcome}`)}
                    />
                    <span className="text-sm text-text-secondary">{reasonText(stage)}</span>
                    {stage.outcome === 'pass' ? null : (
                      <Button
                        variant="ghost"
                        size="xs"
                        className="ml-auto"
                        aria-label={t('autotest.howToFixLabel', {
                          stage: stageName(stage.stage),
                        })}
                        onClick={() => openHelp(helpSectionFor(stage.stage, stage.reason))}
                        data-testid={`autotest-fix-${stage.stage}`}
                      >
                        {t('autotest.howToFix')}
                      </Button>
                    )}
                  </div>
                  {stage.message ? (
                    <p className="mt-1 text-xs text-text-muted">{stage.message}</p>
                  ) : null}
                  {stage.readings && stage.readings.length > 0 ? (
                    <dl className="mt-2 grid grid-cols-[max-content_1fr] gap-x-4 gap-y-0.5 text-xs">
                      {stage.readings.map((reading) => (
                        <div key={reading.label} className="contents">
                          <dt className="text-text-muted">{readingLabel(reading)}</dt>
                          <dd className="figure text-text-primary">{reading.value}</dd>
                        </div>
                      ))}
                    </dl>
                  ) : null}
                </li>
              );
            })}
          </ol>
        </section>
      ) : null}

      <section className="stack-md" aria-labelledby="autotest-records-heading">
        <h2 id="autotest-records-heading" className="heading-3">
          {t('autotest.records')}
        </h2>
        {recordsError ? (
          <ApiActionError error={recordsError} data-testid="autotest-records-error" />
        ) : null}
        <DataTable
          data-testid="autotest-records"
          rows={records ?? []}
          columns={columns}
          getRowKey={(r) => r.id}
          caption={t('autotest.tableCaption')}
          labels={labels}
          loading={records === null && !recordsError}
          pageSize={25}
          onRowClick={(r): void => setSelectedId(r.id)}
          selectedRowKey={shown?.id}
          empty={
            <EmptyState
              icon={<CheckCircle className="h-6 w-6" aria-hidden="true" />}
              title={t('autotest.noRecordsTitle')}
              hint={t('autotest.noRecordsHint')}
            />
          }
        />
      </section>
    </>
  );
}
