/**
 * PerformanceCard: the internet speed test and the iperf3 LAN test.
 *
 * Both run as jobs when a run-all starts (operator and above). The card shows
 * that a test is running, then its result: download and upload with latency
 * and server for the speed test; bandwidth, transfer and, by protocol,
 * retransmits or jitter and loss for iperf3. It also shows iperf3's install
 * state and, when enabled, the local listener.
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card, CardDivider, CardRow, CardValue } from '@mustardseednetworks/ui-shared/Card';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import type { TFunction } from 'i18next';
import type React from 'react';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import { useRole } from '../../contexts/RoleContext';
import { useSettings } from '../../contexts/useSettings';
import { type BoundedJobState, useBoundedJob } from '../../hooks/useBoundedJob';
import { type CardStatus, useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { useIperfServerSync } from '../../hooks/useIperfServerSync';
import { LogComponents, logger } from '../../lib/logger';
import { useCardTestRun, useTestRunStore } from '../../stores/testRunStore';
import {
  cn,
  icon as iconTokens,
  layout,
  radius,
  spacing,
  status as statusColor,
} from '../../styles/theme';
import type { IperfClientRequest } from '../../types/generated/iperf-client-request';
import type { IperfInfoResponse } from '../../types/generated/iperf-info-response';
import type { IperfProgressResponse } from '../../types/generated/iperf-progress-response';
import type { IperfResultResponse } from '../../types/generated/iperf-result-response';
import type { ServerStatus } from '../../types/generated/iperf-server-status';
import type { LatestJobResponse } from '../../types/generated/latest-job-response';
import type { SpeedtestProgressResponse } from '../../types/generated/speedtest-progress-response';
import type { SpeedtestResponse } from '../../types/generated/speedtest-response';
import { ApiActionError } from '../ui/ApiActionError';
import { Gauge } from '../ui/Icons';
import { ProgressRing, PulsingDot, SpeedGauge } from '../ui/SpeedGauge';

interface PerformanceCardProps {
  loading?: boolean;
  runSpeedtestEnabled?: boolean;
  runIperfEnabled?: boolean;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null;
}

function isSpeedtestResult(v: unknown): v is SpeedtestResponse {
  return isRecord(v) && typeof v.download === 'number' && typeof v.upload === 'number';
}

function isIperfResult(v: unknown): v is IperfResultResponse {
  return isRecord(v) && typeof v.bandwidth === 'number' && typeof v.direction === 'string';
}

function isSpeedtestProgress(v: unknown): v is SpeedtestProgressResponse {
  return isRecord(v) && typeof v.phase === 'string' && typeof v.download === 'number';
}

function isIperfProgress(v: unknown): v is IperfProgressResponse {
  return isRecord(v) && typeof v.phase === 'string' && typeof v.progress === 'number';
}

/** The last succeeded run of a kind, for the card to show before it runs again. */
async function latestResult<T>(kind: string, isResult: (v: unknown) => v is T): Promise<T | null> {
  const { job } = await api.get<LatestJobResponse>(
    `/api/v1/jobs/latest?${new URLSearchParams({ kind }).toString()}`,
  );
  return job && isResult(job.result) ? job.result : null;
}

type JobPhase = 'idle' | 'starting' | 'running' | 'stopping' | 'finished' | 'failed';

function isBusy(phase: JobPhase): boolean {
  return phase === 'starting' || phase === 'running' || phase === 'stopping';
}

/**
 * reportOnSettle tells the run orchestrator a card-managed test is over once
 * its job finishes, fails or is stopped, so a run-all never waits on it to its
 * backstop.
 */
function useReportOnSettle(test: string, phase: JobPhase): void {
  const busy = isBusy(phase);
  const wasBusy = useRef(false);
  useEffect(() => {
    if (wasBusy.current && !busy) {
      useTestRunStore.getState().reportComplete(test);
    }
    wasBusy.current = busy;
  }, [test, busy]);
}

/** Stops a running test. The hook's `stop` answers when the job has ended. */
function StopTest<Result>({
  state,
  onStop,
  label,
  'data-testid': testId,
}: {
  state: BoundedJobState<Result>;
  onStop: () => Promise<void>;
  label: string;
  'data-testid': string;
}): React.ReactElement {
  const { t } = useTranslation('cards');
  const text = state.phase === 'stopping' ? t('performance.stopping') : label;
  return (
    <div className={cn(layout.inline.default, spacing.margin.bottom.heading)}>
      <Button
        type="button"
        variant="destructive"
        size="sm"
        onClick={() => void onStop()}
        disabled={state.phase !== 'running'}
        data-testid={testId}
      >
        {text}
      </Button>
      {state.phase === 'running' && state.stopFailed ? (
        <Alert tone="error" size="sm">
          {t('performance.stopFailed')}
        </Alert>
      ) : null}
    </div>
  );
}

function formatSpeed(mbps: number, locale: string): string {
  if (mbps >= 1000) {
    return `${(mbps / 1000).toLocaleString(locale, { minimumFractionDigits: 2, maximumFractionDigits: 2 })} Gbps`;
  }
  return `${mbps.toLocaleString(locale, { minimumFractionDigits: 2, maximumFractionDigits: 2 })} Mbps`;
}

function SpeedtestResultView({ result }: { result: SpeedtestResponse }): React.ReactElement {
  const { t } = useTranslation('cards');
  return (
    <div className={spacing.margin.bottom.heading}>
      <div className={cn(layout.flex.center, spacing.gap.spacious, spacing.padding.bottom.inline)}>
        <SpeedGauge value={result.download} label={t('performance.download')} size="md" />
        <SpeedGauge value={result.upload} label={t('performance.upload')} size="md" />
      </div>
      <CardRow label={t('performance.latency')} value={`${result.latency.toFixed(0)} ms`} />
      <CardRow label={t('performance.server')} value={result.location} />
    </div>
  );
}

function IperfResultView({ result }: { result: IperfResultResponse }): React.ReactElement {
  const { t } = useTranslation('cards');
  const locale = useLocale();
  return (
    <div className={cn(spacing.margin.bottom.heading, 'stack-sm')}>
      {result.direction === 'bidirectional' ? (
        <div className={cn('grid grid-cols-1 sm:grid-cols-2', spacing.gap.default)}>
          <CardValue
            label={t('performance.download')}
            value={formatSpeed(result.downloadBandwidth ?? result.bandwidth, locale)}
            size="md"
            status="success"
          />
          <CardValue
            label={t('performance.upload')}
            value={formatSpeed(result.uploadBandwidth ?? result.bandwidth, locale)}
            size="md"
            status="success"
          />
        </div>
      ) : (
        <CardValue
          label={
            result.direction === 'download' ? t('performance.download') : t('performance.upload')
          }
          value={formatSpeed(result.bandwidth, locale)}
          size="md"
          status="success"
        />
      )}

      {result.direction === 'bidirectional' ? (
        <div className={cn('grid grid-cols-1 sm:grid-cols-2', spacing.gap.default)}>
          {result.downloadTransfer !== undefined ? (
            <CardRow
              label={t('performance.downloadTransfer')}
              value={`${result.downloadTransfer.toFixed(1)} MB`}
            />
          ) : null}
          {result.uploadTransfer !== undefined ? (
            <CardRow
              label={t('performance.uploadTransfer')}
              value={`${result.uploadTransfer.toFixed(1)} MB`}
            />
          ) : null}
        </div>
      ) : (
        <CardRow label={t('performance.transfer')} value={`${result.transfer.toFixed(1)} MB`} />
      )}

      {result.protocol === 'tcp' && result.retransmits > 0 ? (
        <CardRow label={t('performance.retransmits')} value={result.retransmits.toString()} />
      ) : null}
      {result.protocol === 'udp' ? (
        <>
          <CardRow label={t('performance.jitter')} value={`${result.jitter.toFixed(2)} ms`} />
          <CardRow
            label={t('performance.packetLoss')}
            value={`${result.lostPercent.toFixed(2)}%`}
          />
        </>
      ) : null}
    </div>
  );
}

function speedtestPhaseLabel(t: TFunction<'cards'>, phase: string): string {
  switch (phase) {
    case 'finding_server':
      return t('performance.phaseFindingServer');
    case 'testing_latency':
      return t('performance.phaseTestingLatency');
    case 'testing_download':
      return t('performance.phaseTestingDownload');
    case 'testing_upload':
      return t('performance.phaseTestingUpload');
    case 'complete':
      return t('performance.phaseComplete');
    default:
      return t('performance.testInProgress');
  }
}

function iperfPhaseLabel(t: TFunction<'cards'>, phase: string): string {
  switch (phase) {
    case 'connecting':
      return t('performance.phaseConnecting');
    case 'testing':
      return t('performance.phaseTesting');
    case 'complete':
      return t('performance.phaseComplete');
    default:
      return t('performance.testInProgress');
  }
}

/** A running speed test: both gauges live, the phase, and how far it is. */
function SpeedtestLive({ detail }: { detail: unknown }): React.ReactElement {
  const { t } = useTranslation('cards');
  const live = isSpeedtestProgress(detail) ? detail : null;
  return (
    <div className={spacing.margin.bottom.heading} data-testid="speedtest-running">
      <div className={cn(layout.flex.center, spacing.gap.spacious, spacing.padding.bottom.inline)}>
        <SpeedGauge
          value={live?.download ?? 0}
          label={t('performance.download')}
          size="md"
          isRunning={live?.phase === 'testing_download'}
        />
        <SpeedGauge
          value={live?.upload ?? 0}
          label={t('performance.upload')}
          size="md"
          isRunning={live?.phase === 'testing_upload'}
        />
      </div>
      <div className={cn(layout.inline.default, spacing.pad.xs, 'bg-surface-hover', radius.md)}>
        <PulsingDot color="primary" size="sm" />
        <span className="body-small font-medium" data-testid="speedtest-phase">
          {speedtestPhaseLabel(t, live?.phase ?? '')}
        </span>
        {live ? (
          <span className="body-small text-text-muted ml-auto">{Math.round(live.progress)}%</span>
        ) : null}
      </div>
    </div>
  );
}

/** A running iperf3 test: its phase and how far it is. */
function IperfLive({ detail }: { detail: unknown }): React.ReactElement {
  const { t } = useTranslation('cards');
  const live = isIperfProgress(detail) ? detail : null;
  return (
    <div
      className={cn(
        layout.inline.spacious,
        spacing.margin.bottom.heading,
        spacing.pad.sm,
        'bg-surface-hover',
        radius.lg,
      )}
      data-testid="iperf-running"
    >
      <ProgressRing progress={live?.progress ?? 0} size={56} strokeWidth={5} />
      <div className={layout.inline.default}>
        <PulsingDot color="primary" size="sm" />
        <span className="body-small font-medium" data-testid="iperf-phase">
          {iperfPhaseLabel(t, live?.phase ?? '')}
        </span>
      </div>
    </div>
  );
}

// The speed test and the iperf3 client test run as jobs (ADR-0005): POST /jobs
// starts one, the job event stream reports its phase, live rate and end, and
// DELETE /jobs/{id} stops it. Running a test is an operator action.
export function PerformanceCard({
  loading,
  runSpeedtestEnabled = true,
  runIperfEnabled = true,
}: PerformanceCardProps): React.ReactElement {
  const { t } = useTranslation('cards');
  const statusLabel = useCardStatusLabel();
  const { canWrite, loading: roleLoading } = useRole();
  const { iperfSettings } = useSettings();
  const { server, port, protocol, direction, duration } = iperfSettings;

  const speedtest = useBoundedJob<undefined, SpeedtestResponse>('speedtest', isSpeedtestResult);
  const iperf = useBoundedJob<IperfClientRequest, IperfResultResponse>('iperf', isIperfResult);
  useReportOnSettle('speedtest', speedtest.state.phase);
  useReportOnSettle('iperf', iperf.state.phase);

  const speedtestRunning = isBusy(speedtest.state.phase);
  const iperfClientRunning = isBusy(iperf.state.phase);
  // Until a test runs in this view, the card shows the last run on record.
  const [lastSpeedtest, setLastSpeedtest] = useState<SpeedtestResponse | null>(null);
  const [lastIperf, setLastIperf] = useState<IperfResultResponse | null>(null);
  const speedtestResult =
    speedtest.state.phase === 'finished' ? speedtest.state.result : lastSpeedtest;
  const iperfResult = iperf.state.phase === 'finished' ? iperf.state.result : lastIperf;
  const speedtestDetail = speedtest.state.phase === 'running' ? speedtest.state.detail : undefined;
  const iperfDetail = iperf.state.phase === 'running' ? iperf.state.detail : undefined;
  const speedtestError: ActionErrorValue | null =
    speedtest.state.phase === 'failed' ? speedtest.state.error : null;
  const iperfError: ActionErrorValue | null =
    iperf.state.phase === 'failed' ? iperf.state.error : null;

  const [iperfInfo, setIperfInfo] = useState<IperfInfoResponse | null>(null);
  const [iperfInfoRead, setIperfInfoRead] = useState(false);
  const [iperfServerStatus, setIperfServerStatus] = useState<ServerStatus | null>(null);

  useEffect(() => {
    latestResult('speedtest', isSpeedtestResult)
      .then(setLastSpeedtest)
      .catch((err: unknown) => {
        logger.error(LogComponents.SPEEDTEST, 'Failed to read the last speed test', err);
      });
    latestResult('iperf', isIperfResult)
      .then(setLastIperf)
      .catch((err: unknown) => {
        logger.error(LogComponents.IPERF, 'Failed to read the last iperf3 test', err);
      });
    api
      .get<IperfInfoResponse>('/api/v1/iperf/info')
      .then(setIperfInfo)
      .catch((err: unknown) => {
        logger.error(LogComponents.IPERF, 'Failed to read iperf3 info', err);
      })
      .finally(() => setIperfInfoRead(true));
    api
      .get<ServerStatus>('/api/v1/iperf/server/status')
      .then(setIperfServerStatus)
      .catch((err: unknown) => {
        logger.error(LogComponents.IPERF, 'Failed to read iperf3 listener status', err);
      });
  }, []);

  useIperfServerSync({
    installed: iperfInfo?.installed === true,
    enableServer: iperfSettings.enableServer,
    serverPort: iperfSettings.serverPort,
    onStatus: setIperfServerStatus,
  });

  const runSpeedtest = (): void => {
    void speedtest.start(undefined);
  };

  const runIperfClient = (): void => {
    void iperf.start({
      server,
      port,
      protocol,
      direction,
      reverse: direction === 'download',
      duration,
      parallel: 1,
    });
  };

  // A run-all starts each test this card can run. One it cannot (jobs are an
  // operator action, and iperf3 needs the binary and a server) is reported over
  // so the run settles instead of waiting out its backstop.
  useCardTestRun('speedtest', !roleLoading, (): void => {
    if (canWrite && runSpeedtestEnabled && !speedtestRunning) {
      runSpeedtest();
    } else if (!speedtestRunning) {
      useTestRunStore.getState().reportComplete('speedtest');
    }
  });
  useCardTestRun('iperf', !roleLoading && iperfInfoRead, (): void => {
    if (canWrite && runIperfEnabled && !iperfClientRunning && server && iperfInfo?.installed) {
      runIperfClient();
    } else if (!iperfClientRunning) {
      useTestRunStore.getState().reportComplete('iperf');
    }
  });

  const getStatus = (): CardStatus => {
    if (!(runSpeedtestEnabled || runIperfEnabled)) {
      return 'unknown';
    }
    if (loading || speedtestRunning || iperfClientRunning) {
      return 'loading';
    }
    if (speedtestError || iperfError) {
      return 'error';
    }
    if (speedtestResult || iperfResult) {
      return 'success';
    }
    return 'unknown';
  };
  return (
    <Card
      data-testid="card"
      title={t('performance.title')}
      subtitle={t('performance.subtitle')}
      icon={<Gauge className={iconTokens.size.md} />}
      status={getStatus()}
      statusLabel={statusLabel(getStatus())}
    >
      <div>
        {canWrite ? null : (
          <p
            className={cn('caption text-text-secondary', spacing.margin.bottom.inline)}
            data-testid="performance-operator-needed"
          >
            {t('performance.operatorNeeded')}
          </p>
        )}
        {/* Internet Speed Section */}
        <p className={cn('caption font-medium', spacing.margin.bottom.inline)}>
          {t('performance.internetSpeed')}
        </p>

        {speedtestRunning ? (
          <>
            <SpeedtestLive detail={speedtestDetail} />
            <StopTest
              state={speedtest.state}
              onStop={speedtest.stop}
              label={t('performance.stopSpeedtest')}
              data-testid="speedtest-stop"
            />
          </>
        ) : null}

        {!speedtestRunning && speedtestResult ? (
          <SpeedtestResultView result={speedtestResult} />
        ) : null}

        {speedtestRunning || speedtestResult || speedtestError ? null : (
          <p className={cn('body-small', spacing.margin.bottom.inline)}>
            {t('performance.noResults')}
          </p>
        )}

        <ApiActionError
          error={speedtestError}
          {...(canWrite ? { onRetry: runSpeedtest } : {})}
          data-testid="speedtest-action-error"
        />

        <CardDivider />

        {/* LAN Speed (iperf3) Section */}
        <p
          className={cn(
            'caption font-medium',
            spacing.margin.bottom.inline,
            spacing.margin.top.inline,
          )}
        >
          {t('performance.lanSpeed')}
          {iperfInfo?.version ? (
            <span className={cn('text-text-muted font-normal', spacing.margin.left.inline)}>
              {iperfInfo.version}
            </span>
          ) : null}
        </p>

        {iperfInfo?.installed ? null : (
          <p className={cn('body-small text-status-warning', spacing.margin.bottom.heading)}>
            {t('performance.iperfNotInstalled')}
          </p>
        )}

        {iperfInfo?.installed ? (
          <>
            {/* Config Summary */}
            {iperfSettings.server ? (
              <div
                className={cn(
                  'caption',
                  spacing.margin.bottom.heading,
                  spacing.pad.sm,
                  'bg-surface-hover',
                  radius.default,
                )}
              >
                <div className={layout.flex.between}>
                  <span>{t('performance.server')}:</span>
                  <span className="text-text-primary">
                    {iperfSettings.server}:{iperfSettings.port}
                  </span>
                </div>
                <div className={layout.flex.between}>
                  <span>{t('performance.test')}:</span>
                  <span className="text-text-primary">
                    {iperfSettings.protocol.toUpperCase()}{' '}
                    {iperfSettings.direction === 'bidirectional'
                      ? t('performance.both')
                      : iperfSettings.direction}
                  </span>
                </div>
              </div>
            ) : (
              <p className={cn('caption', spacing.margin.bottom.heading)}>
                {t('performance.configureServer')}
              </p>
            )}

            {/* Client Status/Results */}
            {iperfClientRunning ? (
              <>
                <IperfLive detail={iperfDetail} />
                <StopTest
                  state={iperf.state}
                  onStop={iperf.stop}
                  label={t('performance.stopIperf')}
                  data-testid="iperf-stop"
                />
              </>
            ) : null}

            {!iperfClientRunning && iperfResult ? <IperfResultView result={iperfResult} /> : null}

            <ApiActionError
              error={iperfError}
              {...(canWrite ? { onRetry: runIperfClient } : {})}
              data-testid="iperf-action-error"
            />

            {/* Server status indicator (if enabled) */}
            {iperfSettings.enableServer ? (
              <div
                className={cn(
                  'caption',
                  layout.flex.between,
                  'pad-sm bg-surface-hover',
                  radius.default,
                )}
              >
                <span>{t('performance.serverMode')}</span>
                <span
                  className={
                    iperfServerStatus?.running ? statusColor.text.success : 'text-text-muted'
                  }
                >
                  {iperfServerStatus?.running
                    ? t('performance.listening', {
                        port: iperfServerStatus.port,
                      })
                    : t('performance.stopped')}
                </span>
              </div>
            ) : null}
          </>
        ) : null}
      </div>
    </Card>
  );
}
