import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CopyButton } from '@mustardseednetworks/ui-shared/CopyButton';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { useCopyButton } from '../../hooks/useCopyButton';
/**
 * PathDiscoveryCard Component
 *
 * Purpose: Provides combined L2+L3 network path tracing functionality.
 * Displays hop-by-hop network path with latency, hostname resolution,
 * and L2 switch path with port details.
 *
 * Key Features:
 * - Traceroute (L3) with ICMP, UDP, or TCP protocols
 * - L2 switch path via LLDP/CDP/EDP + SNMP
 * - Device selector with discovered devices
 * - Quick target buttons for common destinations
 * - Visual RTT bar indicator for each hop
 * - L2 path diagram with port details
 * - Export results as JSON or CSV
 *
 * Usage:
 * ```typescript
 * <PathDiscoveryCard gateway="192.168.1.1" dnsServer="8.8.8.8" />
 * ```
 *
 * Dependencies: Card UI, theme utilities, path discovery API
 */

import { valibotResolver } from '@hookform/resolvers/valibot';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { Card, CardDivider, CardValue } from '@mustardseednetworks/ui-shared/Card';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import type React from 'react';
import { useEffect, useRef, useState } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import { useRole } from '../../contexts/RoleContext';
import { type CardStatus, useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { usePlatformCapabilities } from '../../hooks/usePlatformCapabilities';
import { LogComponents, logger } from '../../lib/logger';
import { PathDiscoverySchema } from '../../schemas/forms';
import {
  cn,
  icon as iconTokens,
  layout,
  radius,
  spacing,
  status as statusColor,
} from '../../styles/theme';
import type { PathResponse, TracerouteHop } from '../../types';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';
import { Route } from '../ui/Icons';
import { PathTimeline } from './PathDiscoveryTimeline';
import { formatRtt, getMaxRtt } from './pathDiscoveryHelpers';

type Protocol = 'icmp' | 'udp' | 'tcp';

/** WebSocket message for streaming traceroute hops */
export interface TraceHopMessage {
  target: string;
  targetIp: string;
  protocol: string;
  hop: TracerouteHop;
  completed: boolean;
}

interface PathDiscoveryCardProps {
  gateway?: string;
  dnsServer?: string;
  /** Optional callback to register for traceHop WebSocket messages */
  onRegisterTraceHandler?: (handler: (msg: TraceHopMessage) => void) => () => void;
}

/** The card status from the worst hop of the last trace. */
function pathCardStatus(
  loading: boolean,
  error: ActionErrorValue | null,
  result: PathResponse | null,
): CardStatus {
  if (loading) {
    return 'loading';
  }
  if (error) {
    return 'error';
  }
  if (!result) {
    return 'unknown';
  }
  // L3Hop.state is 'timeout' | 'reply'; absence of reply = error state.
  const l3Hops = result.l3Path?.hops || [];
  const hasTimeouts = l3Hops.some((h) => h.state === 'timeout');
  const hasHighLatency = l3Hops.some((h) => h.rtt > 100000000); // > 100ms
  if (hasTimeouts || hasHighLatency) {
    return 'warning';
  }
  if (result.l3Path?.completed || result.l2Path) {
    return 'success';
  }
  return 'warning';
}

export function PathDiscoveryCard({
  gateway,
  dnsServer,
  onRegisterTraceHandler,
}: PathDiscoveryCardProps): React.ReactElement {
  const { t } = useTranslation('cards');
  const { canWrite } = useRole();
  const copyButton = useCopyButton();

  const {
    register,
    handleSubmit,
    control,
    setValue,
    formState: { errors },
  } = useForm<{ target: string; protocol: Protocol; port: number }>({
    resolver: valibotResolver(PathDiscoverySchema),
    defaultValues: { target: '', protocol: 'icmp', port: 80 },
    mode: 'onBlur',
  });
  // useWatch, not watch(): the React Compiler skips a component that calls
  // react-hook-form's watch().
  const [target, protocol, port] = useWatch({ control, name: ['target', 'protocol', 'port'] });
  const setTarget = (next: string): void => {
    setValue('target', next, { shouldValidate: true, shouldDirty: true });
  };
  // Not offered where the system cannot name the routers (D-SEED-339).
  const icmpOnly = usePlatformCapabilities().all.some(
    (entry) => entry.capability === 'traceroute_tcp_udp' && entry.level === 'none',
  );
  const usedProtocol = icmpOnly ? 'icmp' : protocol;
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<PathResponse | null>(null);
  // The failure stays until the target, protocol or port changes.
  const action = useApiActionError([target, protocol, port]);
  const { error } = action;
  const [expandedL2Hop, setExpandedL2Hop] = useState<number | null>(null);

  // Streaming hops received via WebSocket (accumulates as trace progresses)
  const [streamingHops, setStreamingHops] = useState<TracerouteHop[]>([]);
  const [_streamingTarget, setStreamingTarget] = useState<string>('');
  const activeTraceRef = useRef<string | null>(null);

  // Handle WebSocket trace hop messages for real-time updates
  const handleTraceHop = (msg: TraceHopMessage) => {
    // Only process if this is for our active trace
    if (activeTraceRef.current !== msg.target) {
      return;
    }

    setStreamingHops((prev) => {
      // Avoid duplicates by checking TTL
      if (prev.some((h) => h.ttl === msg.hop.ttl)) {
        return prev;
      }
      return [...prev, msg.hop].sort((a, b) => a.ttl - b.ttl);
    });
    setStreamingTarget(msg.target);

    if (msg.completed) {
      // Trace complete - the HTTP response will have the full result
      activeTraceRef.current = null;
    }
  };

  // Register for WebSocket trace hop messages
  useEffect(() => {
    if (!onRegisterTraceHandler) {
      return;
    }
    return onRegisterTraceHandler(handleTraceHop);
  }, [onRegisterTraceHandler, handleTraceHop]);

  // Run path discovery (always L2+L3 combined)
  const runTrace = (traceTarget: string): Promise<void> => {
    if (!traceTarget.trim()) {
      return Promise.resolve();
    }

    setLoading(true);
    setResult(null);
    setExpandedL2Hop(null);
    setStreamingHops([]); // Clear streaming hops
    setStreamingTarget(traceTarget.trim());
    activeTraceRef.current = traceTarget.trim(); // Set active trace target

    // A promise chain, not try/finally: the React Compiler cannot lower
    // a finally clause and would skip the whole component.
    return action
      .run(() =>
        api.post<PathResponse>('/api/v1/path/path', {
          source: 'self',
          destination: traceTarget.trim(),
          method: 'both', // Always do both L2+L3
          protocol: usedProtocol,
          port: usedProtocol !== 'icmp' ? port : undefined,
        }),
      )
      .then((outcome) => {
        if (outcome.ok) {
          setResult(outcome.value);
          setStreamingHops([]); // Clear streaming hops now that we have full result
        }
        activeTraceRef.current = null;
      })
      .finally(() => setLoading(false));
  };

  const traceInBackground = (traceTarget: string): void => {
    runTrace(traceTarget).catch((err: unknown) => {
      logger.error(LogComponents.NETWORK, 'Path trace failed unexpectedly', err);
    });
  };

  const onSubmit = ({ target: traceTarget }: { target: string }): void => {
    traceInBackground(traceTarget);
  };

  // A quick target fills the field first and traces on the next render, so the
  // failure is recorded against the new field value and stays visible.
  const [queuedTarget, setQueuedTarget] = useState<string | null>(null);
  useEffect(() => {
    if (queuedTarget === null) {
      return;
    }
    setQueuedTarget(null);
    traceInBackground(queuedTarget);
  }, [queuedTarget, traceInBackground]);
  const traceQuick = (quickTarget: string): void => {
    setTarget(quickTarget);
    setQueuedTarget(quickTarget);
  };
  const traceGateway = (): void => {
    if (gateway) {
      traceQuick(gateway);
    }
  };
  const traceDns = (): void => traceQuick(dnsServer || '8.8.8.8');
  const traceInternet = (): void => traceQuick('8.8.8.8');

  // Export as JSON
  const exportJson = () => {
    if (!result) {
      return;
    }
    const blob = new Blob([JSON.stringify(result, null, 2)], {
      type: 'application/json',
    });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `path-discovery-${target}-${Date.now()}.json`;
    a.click();
    URL.revokeObjectURL(url);
  };

  // Export as CSV
  const exportCsv = () => {
    if (!result) {
      return;
    }

    let csvContent = '';

    // L3 path section
    if (result.l3Path) {
      csvContent += 'L3 Path\n';
      csvContent += 'TTL,IP,Hostname,RTT (ms),State\n';
      csvContent += result.l3Path.hops
        .map(
          (h) =>
            `${h.ttl},${h.ip || '*'},${h.hostname || ''},${h.rtt > 0 ? (h.rtt / 1_000_000).toFixed(2) : ''},${h.state}`,
        )
        .join('\n');
    }

    // L2 path section
    if (result.l2Path) {
      if (csvContent) {
        csvContent += '\n\n';
      }
      csvContent += 'L2 Path\n';
      csvContent += 'Device,Device IP,Ingress Port,Egress Port,Source\n';
      csvContent += result.l2Path.hops
        .map(
          (h) =>
            `${h.device},${h.deviceIp},${h.ingressPort?.name || ''},${h.egressPort?.name || ''},${h.source}`,
        )
        .join('\n');
    }

    const blob = new Blob([csvContent], { type: 'text/csv' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `path-discovery-${target}-${Date.now()}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const cardStatus = pathCardStatus(loading, error, result);
  const statusLabel = useCardStatusLabel();

  const maxRtt = result?.l3Path ? getMaxRtt(result.l3Path.hops) : 1;

  return (
    <Card
      data-testid="card"
      title={t('pathDiscovery.title')}
      icon={<Route className={iconTokens.size.md} />}
      status={cardStatus}
      statusLabel={statusLabel(cardStatus)}
    >
      {/* Target Input Form - Responsive layout for various screen sizes */}
      {canWrite ? (
        <form
          // handleSubmit runs in the handler, not in render: the React
          // Compiler refuses a render-time call that is handed the
          // ref-writing onSubmit.
          onSubmit={(event) => handleSubmit(onSubmit)(event)}
          className={cn('stack-sm', spacing.margin.bottom.content)}
        >
          {/* Target Input Row - Stack on mobile, inline on larger screens */}
          <div className="flex flex-col sm:flex-row gap-compact">
            {/* Target input - full width on mobile */}
            <Input
              {...register('target')}
              placeholder={t('pathDiscovery.enterTarget')}
              aria-label={t('pathDiscovery.enterTarget')}
              disabled={loading}
              className="flex-1"
            />

            {/* Protocol and Trace button group - inline always */}
            <div className="flex items-center gap-compact shrink-0">
              {/* Protocol selector - styled to match design system */}
              {icmpOnly ? null : (
                <Tooltip text={t('pathDiscovery.protocol')}>
                  <div className="w-24 shrink-0">
                    {/* title alone does not name a form control (axe
                      label-title-only); the inline layout has no room for a
                      visible label beside a select this narrow. */}
                    <Select
                      aria-label={t('pathDiscovery.protocol')}
                      value={protocol}
                      disabled={loading}
                      onValueChange={(value): void =>
                        setValue('protocol', value as Protocol, { shouldDirty: true })
                      }
                      options={[
                        { value: 'icmp', label: 'ICMP' },
                        { value: 'udp', label: 'UDP' },
                        { value: 'tcp', label: 'TCP' },
                      ]}
                    />
                  </div>
                </Tooltip>
              )}

              {/* Port input (only for TCP/UDP) */}
              {usedProtocol !== 'icmp' && (
                <div className="w-20 shrink-0">
                  <Input
                    type="number"
                    {...register('port', { valueAsNumber: true })}
                    placeholder={t('pathDiscovery.port')}
                    aria-label={t('pathDiscovery.port')}
                    min={1}
                    max={65535}
                    disabled={loading}
                  />
                </div>
              )}

              <Button
                type="submit"
                variant="primary"
                size="sm"
                disabled={loading || !target?.trim()}
                className="whitespace-nowrap"
              >
                {t('pathDiscovery.trace')}
              </Button>
            </div>
          </div>
          {icmpOnly ? (
            <p className="caption text-text-muted">{t('pathDiscovery.icmpOnly')}</p>
          ) : null}
          {errors.target ? (
            <p className={cn('caption', statusColor.text.error)}>{errors.target.message}</p>
          ) : null}
          {errors.port ? (
            <p className={cn('caption', statusColor.text.error)}>{errors.port.message}</p>
          ) : null}

          {/* Quick Targets - Wrap on small screens */}
          <div className="flex items-center gap-compact flex-wrap">
            <span className="caption text-text-muted shrink-0">{t('pathDiscovery.quick')}:</span>
            <div className="flex items-center gap-1.5 flex-wrap">
              <Button
                variant="ghost"
                size="sm"
                onClick={traceGateway}
                disabled={loading || !gateway}
                className="whitespace-nowrap"
              >
                {' '}
                {t('pathDiscovery.gateway')}
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={traceDns}
                disabled={loading}
                className="whitespace-nowrap"
              >
                {' '}
                {t('pathDiscovery.dns')}
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={traceInternet}
                disabled={loading}
                className="whitespace-nowrap"
              >
                {' '}
                {t('pathDiscovery.internet')}
              </Button>
            </div>
          </div>
        </form>
      ) : (
        <p className="body-small text-text-secondary" data-testid="path-discovery-read-only">
          {t('pathCheck.readOnly')}
        </p>
      )}
      {canWrite ? <CardDivider /> : null}
      {/* Loading State with Streaming Hops */}
      {loading ? (
        <div className="stack-sm">
          <CardValue
            value={
              streamingHops.length > 0
                ? t('pathDiscovery.tracingHops', {
                    count: streamingHops.length,
                  })
                : t('pathDiscovery.tracing')
            }
            size="lg"
          />
          {/* Show streaming hops in real-time */}
          {streamingHops.length > 0 ? (
            <div className="stack-xs">
              {streamingHops.map((hop) => (
                <div key={hop.ttl} className="flex items-center gap-compact py-compact">
                  <span className="w-6 text-xs text-text-muted font-mono">{hop.ttl}</span>
                  <span
                    className={cn(
                      'flex-1 text-sm font-mono',
                      hop.state === 'timeout' ? 'text-text-muted' : 'text-text-primary',
                    )}
                  >
                    {hop.ip || '*'}
                  </span>
                  <span className="text-xs text-text-muted">{formatRtt(hop.rtt)}</span>
                </div>
              ))}
              {/* Pulsing indicator for next hop */}
              <div className="flex items-center gap-compact py-compact animate-pulse">
                <span className="w-6 text-xs text-text-muted font-mono">
                  {streamingHops.length + 1}
                </span>
                <span className="text-sm text-text-muted">...</span>
              </div>
            </div>
          ) : null}
        </div>
      ) : null}
      {/* Error State */}
      {loading ? null : (
        <ApiActionError
          error={error}
          onRetry={(): void => traceInBackground(target)}
          data-testid="path-action-error"
        />
      )}
      {/* Results */}
      {result && !loading ? (
        <div className="stack">
          {/* Unified L2+L3 path: source -> switches -> routers -> destination */}
          <PathTimeline
            result={result}
            maxRtt={maxRtt}
            expandedL2Hop={expandedL2Hop}
            onToggleL2Hop={setExpandedL2Hop}
            t={t}
          />

          {/* Export Actions */}
          <div
            className={cn(
              layout.inline.default,
              'flex-wrap',
              spacing.gap.compact,
              spacing.margin.top.inline,
            )}
          >
            <Button variant="ghost" size="sm" onClick={exportJson}>
              {' '}
              {t('pathDiscovery.exportJSON')}
            </Button>
            <Button variant="ghost" size="sm" onClick={exportCsv}>
              {' '}
              {t('pathDiscovery.exportCSV')}
            </Button>
            <CopyButton
              {...copyButton}
              text={JSON.stringify(result, null, 2)}
              variant="ghost"
              data-testid="path-discovery-copy"
            />
            <Button
              variant="ghost"
              size="sm"
              onClick={(): void => {
                traceInBackground(target);
              }}
              disabled={loading}
            >
              {' '}
              {t('pathDiscovery.rerun')}
            </Button>
          </div>
        </div>
      ) : null}
      {/* Empty State - improved visual design */}
      {result || loading || error || !canWrite ? null : (
        <div
          className={cn(
            spacing.pad.default,
            'text-center',
            'bg-surface-base/50',
            radius.lg,
            'border border-dashed border-surface-border',
          )}
        >
          <div className="text-text-muted mb-2">
            <Route className={cn(iconTokens.size.lg, 'mx-auto text-current/40')} />
          </div>
          <p className="body-small text-text-muted">{t('pathDiscovery.enterTarget')}</p>
          <p className="caption text-text-muted mt-tight">{t('pathDiscovery.emptyHint')}</p>
        </div>
      )}
    </Card>
  );
}
