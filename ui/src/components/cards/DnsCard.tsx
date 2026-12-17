import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';

/**
 * DNSCard Component
 *
 * Purpose: Comprehensive DNS diagnostic card showing forward/reverse lookups, DNS server testing,
 * and per-server resolution times. Detects DNS configuration issues and performance problems.
 *
 * Key Features:
 * - Tests forward (hostname→IP) and reverse (IP→hostname) lookups for IPv4 and IPv6
 * - Measures DNS query latency with configurable thresholds (warning/critical)
 * - Per-server testing: tests each configured DNS server independently
 * - Displays resolved IP addresses and error messages for failed lookups
 * - CollapsibleSection for each lookup type with detailed results
 * - Status color-coding based on response times and threshold settings
 *
 * Usage:
 * ```typescript
 * <DNSCard
 *   data={dnsTestData}
 *   loading={isRunning}
 * />
 * ```
 *
 * Dependencies: Card UI components, StatusBadge, CollapsibleSection, useSettings hook, Icons, theme utilities
 * State: Receives test data and thresholds from parent component and settings context
 */

import { Card, CardDivider, type CardStatus, CardValue } from '@mustardseednetworks/ui-shared/Card';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { StatusIndicator } from '@mustardseednetworks/ui-shared/StatusPill';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useSettings } from '../../contexts/useSettings';
import { useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { formatTime } from '../../lib/format';
import { cn, icon as iconTokens, layout, spacing, status as statusColor } from '../../styles/theme';
import type { DNSLookupResult } from '../../types/generated/dns-response';
import { Globe } from '../ui/Icons';
import { TelemetryTrend } from './TelemetryTrend';

interface LookupResult {
  outcome: DNSLookupResult['outcome'];
  time: number; // ms
  timeMs: number;
  status: CardStatus;
  error?: string;
  resolved?: string[];
}

// A lookup that failed or came back empty resolves nothing.
function answeredNothing(lookup: LookupResult): boolean {
  return !lookup.resolved?.length;
}

interface ServerTestResult {
  server: string;
  forward: LookupResult | null;
  forwardIpv6: LookupResult | null;
  status: CardStatus;
  avgTimeMs: number;
}

/** Whose resolvers `servers` describes; see internal/diagnostics/dns.Scope. */
export type DnsServerScope = 'interface' | 'system';

export interface DnsData {
  server: string;
  servers?: string[]; // All configured DNS servers
  /** Absent on a payload that predates the scoping (#2690); read as system. */
  serverScope?: DnsServerScope;
  testHostname: string;
  forward: LookupResult | null;
  forwardIpv6?: LookupResult | null;
  reverse: LookupResult | null;
  reverseIpv6?: LookupResult | null;
  perServerResults?: ServerTestResult[];
}

interface DnsCardProps {
  data: DnsData | null;
  loading?: boolean;
}

/**
 * An interface-scoped result with no servers is an honest absence: the link
 * has no resolvers, which is a different statement from "we could not tell",
 * and neither is "DNS is broken". It is the reason no lookup was run.
 */
function hasNoResolversOfItsOwn(data: DnsData): boolean {
  return data.serverScope === 'interface' && (data.servers?.length ?? 0) === 0;
}

function getStatusColorClass(status: string): string {
  if (status === 'success') {
    return statusColor.text.success;
  }
  if (status === 'warning') {
    return statusColor.text.warning;
  }
  return statusColor.text.error;
}

// Helper to get aggregated status from server results (avoids nested ternary)
function getAggregatedStatus(results: ServerTestResult[]): 'error' | 'warning' | 'success' {
  if (results.some((s) => s.status === 'error')) {
    return 'error';
  }
  if (results.some((s) => s.status === 'warning')) {
    return 'warning';
  }
  return 'success';
}

function LookupRow({
  label,
  record,
  lookup,
}: {
  label: string;
  record: 'A' | 'AAAA' | 'PTR';
  lookup: LookupResult | null | undefined;
}): JSX.Element | null {
  const { t } = useTranslation('cards');
  const labelFor = useCardStatusLabel();
  if (!lookup) {
    return null;
  }
  const text =
    lookup.resolved?.[0] ??
    (lookup.outcome === 'failed' ? t('dns.lookupFailed') : t('dns.noRecord', { record }));

  const statusBadge = lookup.status;
  const statusClass = getStatusColorClass(statusBadge);

  return (
    <div className={spacing.margin.bottom.inline}>
      <div className={layout.flex.between}>
        <span className="caption">{label}</span>
        <span className={layout.inline.default}>
          <StatusIndicator tone={statusBadge} label={labelFor(statusBadge)} />
          <span className={cn('caption font-medium', statusClass)}>
            {formatTime(lookup.timeMs || lookup.time)}
          </span>
        </span>
      </div>
      <Tooltip text={text}>
        <span className="body-small truncate">{text}</span>
      </Tooltip>
    </div>
  );
}

export function DnsCard({ data, loading }: DnsCardProps): JSX.Element {
  const { t } = useTranslation('cards');
  const labelFor = useCardStatusLabel();
  // The profile's "warning" bound is the card's critical one, as on Gateway.
  const dnsCriticalMs = useSettings().thresholds?.dns?.warning ?? 200;

  if (loading) {
    return (
      <Card
        title={t('dns.title')}
        icon={<Globe className={iconTokens.size.md} />}
        status="loading"
        statusLabel={labelFor('loading')}
        data-testid="card"
      >
        <CardValue value={t('dns.testing')} size="lg" />
      </Card>
    );
  }

  if (!data) {
    return (
      <Card
        title={t('dns.title')}
        icon={<Globe className={iconTokens.size.md} />}
        status="unknown"
        statusLabel={labelFor('unknown')}
        data-testid="card"
      >
        <CardValue value={t('dns.noData')} size="md" />
      </Card>
    );
  }

  if (hasNoResolversOfItsOwn(data)) {
    return (
      <Card
        title={t('dns.title')}
        icon={<Globe className={iconTokens.size.md} />}
        status="warning"
        statusLabel={labelFor('warning')}
        data-testid="card"
      >
        <CardValue value={t('dns.noResolvers')} size="md" />
        <p className="caption">{t('dns.noResolversHint')}</p>
      </Card>
    );
  }

  // Determine overall status based on forward/reverse lookups
  let overallStatus: CardStatus = 'success';
  const lookups = [data.forward, data.forwardIpv6, data.reverse, data.reverseIpv6];
  if (lookups.some((l) => l?.status === 'error')) {
    overallStatus = 'error';
  } else if (lookups.some((l) => l?.status === 'warning')) {
    overallStatus = 'warning';
  }

  // Show all DNS servers if available
  // An empty server is the system resolver.
  const servers =
    data.servers && data.servers.length > 0
      ? data.servers
      : [data.server || t('dns.systemResolver')];

  return (
    <Card
      title={t('dns.title')}
      icon={<Globe className={iconTokens.size.md} />}
      status={overallStatus}
      statusLabel={labelFor(overallStatus)}
      data-testid="card"
    >
      {/* DNS Servers */}
      <div className={spacing.margin.bottom.inline}>
        <p className={cn('caption', spacing.margin.bottom.tight)}>
          {data.serverScope === 'interface' ? t('dns.scopeInterface') : t('dns.dnsServers')}
        </p>
        <div className="stack-xs">
          {servers.map((server) => (
            <p key={server} className="body-small font-mono break-all">
              {server}
            </p>
          ))}
        </div>
      </div>
      {data.serverScope === 'system' ? <p className="caption">{t('dns.scopeSystemHint')}</p> : null}
      <p className="caption">{t('dns.testingHost', { hostname: data.testHostname })}</p>
      <CardDivider />
      {/* IPv4 Lookups */}
      {data.forward || data.reverse ? (
        <div className={spacing.margin.bottom.inline}>
          <p className={cn('caption font-medium', spacing.margin.bottom.tight)}>IPv4</p>
          <LookupRow label={t('dns.forwardA')} record="A" lookup={data.forward} />
          <LookupRow label={t('dns.reversePTR')} record="PTR" lookup={data.reverse} />
        </div>
      ) : null}
      <TelemetryTrend kind="dns" threshold={dnsCriticalMs} />
      {/* IPv6 Lookups */}
      {data.forwardIpv6 || data.reverseIpv6 ? (
        <>
          <CardDivider />
          <div>
            <p className={cn('caption font-medium', spacing.margin.bottom.tight)}>IPv6</p>
            <LookupRow label={t('dns.forwardAAAA')} record="AAAA" lookup={data.forwardIpv6} />
            <LookupRow label={t('dns.reversePTR')} record="PTR" lookup={data.reverseIpv6} />
          </div>
        </>
      ) : null}
      {/* Per-Server Results (collapsible) */}
      {data.perServerResults && data.perServerResults.length > 0 && (
        <>
          <CardDivider />
          <CollapsibleSection
            title={t('dns.serverTests')}
            count={data.perServerResults.length}
            variant="compact"
            status={getAggregatedStatus(data.perServerResults)}
            statusLabel={labelFor(getAggregatedStatus(data.perServerResults))}
          >
            {data.perServerResults.map((server) => (
              <div key={server.server} className={spacing.chip.sm}>
                <div className={cn(layout.flex.between, spacing.margin.bottom.tight)}>
                  <span className="caption font-mono">{server.server}</span>
                  <span className={cn('caption font-medium', getStatusColorClass(server.status))}>
                    {formatTime(server.avgTimeMs)}
                  </span>
                </div>
                {server.forward ? (
                  <div className={cn(layout.flex.between, 'caption')}>
                    <span>A</span>
                    <span className={layout.inline.default}>
                      <StatusIndicator
                        tone={server.forward.status}
                        label={labelFor(server.forward.status)}
                      />
                      <span className={getStatusColorClass(server.forward.status)}>
                        {answeredNothing(server.forward)
                          ? 'N/A'
                          : formatTime(server.forward.timeMs)}
                      </span>
                    </span>
                  </div>
                ) : null}
                {server.forwardIpv6 ? (
                  <div className={cn(layout.flex.between, 'caption')}>
                    <span>AAAA</span>
                    <span className={layout.inline.default}>
                      <StatusIndicator
                        tone={server.forwardIpv6.status}
                        label={labelFor(server.forwardIpv6.status)}
                      />
                      <span className={getStatusColorClass(server.forwardIpv6.status)}>
                        {answeredNothing(server.forwardIpv6)
                          ? 'N/A'
                          : formatTime(server.forwardIpv6.timeMs)}
                      </span>
                    </span>
                  </div>
                ) : null}
              </div>
            ))}
          </CollapsibleSection>
        </>
      )}
    </Card>
  );
}
