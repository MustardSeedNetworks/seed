/**
 * PublicIPCard Component
 *
 * Purpose: Displays the public IPv4 and IPv6 addresses as seen from the internet.
 * Shows when these addresses were last checked and any lookup errors.
 *
 * Key Features:
 * - Dual-stack support: shows both IPv4 and IPv6 public addresses
 * - Timestamp: displays when addresses were last verified (e.g., "5m ago", "just now")
 * - Error handling: shows error message if lookup fails
 * - Status indication: success (has IP), error (lookup failed), unknown (no data)
 * - Geolocation: displays ISP/ASN and location information when available
 * - IP History: collapsible section showing previous IP addresses
 *
 * Usage:
 * ```typescript
 * <PublicIPCard
 *   data={publicIPData}
 *   loading={isFetching}
 * />
 * ```
 *
 * Dependencies: BaseCard, Card UI components, CollapsibleSection, Globe icon, theme utilities
 * State: Receives data from parent component via props
 */

import { CardDivider, CardRow, CardValue } from '@mustardseednetworks/ui-shared/Card';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import type React from 'react';
import { useTranslation } from 'react-i18next';
import type { CardStatus } from '../../hooks/useCardStatusLabel';
import { icon as iconTokens } from '../../styles/theme';
import type { PublicIPResponse } from '../../types/generated/public-ip-response';
import { Globe } from '../ui/Icons';
import { BaseCard } from './BaseCard';

interface PublicIpCardProps {
  data: PublicIPResponse | null;
  loading?: boolean;
}

function formatLastChecked(isoDate: string, locale: string, unknown: string): string {
  try {
    const date = new Date(isoDate);
    const now = new Date();
    const diffMs = now.getTime() - date.getTime();
    const diffMins = Math.floor(diffMs / 60000);
    const ago = new Intl.RelativeTimeFormat(locale, { numeric: 'auto', style: 'narrow' });

    if (diffMins < 1) {
      return ago.format(0, 'second');
    }
    if (diffMins < 60) {
      return ago.format(-diffMins, 'minute');
    }

    const diffHours = Math.floor(diffMins / 60);
    if (diffHours < 24) {
      return ago.format(-diffHours, 'hour');
    }

    return date.toLocaleDateString(locale);
  } catch {
    return unknown;
  }
}

/**
 * Format a date range for history display
 */
function formatDateRange(firstSeen: string, lastSeen: string, locale: string): string {
  const first = new Date(firstSeen);
  const last = new Date(lastSeen);
  const firstStr = first.toLocaleDateString(locale);
  const lastStr = last.toLocaleDateString(locale);

  if (firstStr === lastStr) {
    return firstStr;
  }
  return `${firstStr} - ${lastStr}`;
}

/**
 * Format ISP/ASN display string
 * Shows "AS15169 Google LLC" style format
 */
function formatIspAsn(asn?: string, org?: string, isp?: string): string | null {
  const asnPart = asn ? `AS${asn.replace(/^AS/i, '')}` : null;
  const namePart = org || isp;

  if (asnPart && namePart) {
    return `${asnPart} ${namePart}`;
  }
  if (asnPart) {
    return asnPart;
  }
  if (namePart) {
    return namePart;
  }
  return null;
}

/**
 * Format location string from geo fields
 * Shows "City, Region, Country" format, omitting missing parts
 */
function formatLocation(city?: string, region?: string, country?: string): string | null {
  const parts = [city, region, country].filter(Boolean);
  return parts.length > 0 ? parts.join(', ') : null;
}

function getStatus(data: PublicIPResponse): CardStatus {
  if (data.error && !data.ipv4 && !data.ipv6) {
    return 'error';
  }
  if (data.ipv4 || data.ipv6) {
    return 'success';
  }
  return 'unknown';
}

export function PublicIpCard({ data, loading }: PublicIpCardProps): React.ReactElement {
  const { t } = useTranslation('cards');
  const locale = useLocale();

  return (
    <BaseCard
      title={t('publicIp.title')}
      icon={<Globe className={iconTokens.size.md} />}
      data={data}
      loading={loading}
      getStatus={getStatus}
      loadingContent={<CardValue value={t('publicIp.checking')} size="lg" />}
      emptyMessage={t('publicIp.unableToDetect')}
    >
      {(ipData: PublicIPResponse): React.ReactElement => {
        const ispAsnDisplay = formatIspAsn(ipData.asn, ipData.org, ipData.isp);
        const locationDisplay = formatLocation(ipData.city, ipData.region, ipData.country);
        const hasHistory = ipData.history && ipData.history.length > 0;

        return (
          <>
            {/* IPv4 Address */}
            {ipData.ipv4 ? (
              <>
                <p className="caption font-medium">{t('publicIp.ipv4')}</p>
                <CardValue value={ipData.ipv4} size="lg" />
              </>
            ) : (
              <>
                <p className="caption font-medium">{t('publicIp.ipv4')}</p>
                <p className="body-small text-text-muted">{t('publicIp.notAvailable')}</p>
              </>
            )}
            <CardDivider />
            {/* IPv6 Address */}
            {ipData.ipv6 ? (
              <>
                <p className="caption font-medium">{t('publicIp.ipv6')}</p>
                <p className="body-small font-mono break-all text-text-primary">{ipData.ipv6}</p>
              </>
            ) : (
              <>
                <p className="caption font-medium">{t('publicIp.ipv6')}</p>
                <p className="body-small text-text-muted">{t('publicIp.notAvailable')}</p>
              </>
            )}
            {/* ISP/ASN - only show if available */}
            {ispAsnDisplay ? (
              <>
                <CardDivider />
                <CardRow label={t('publicIp.ispAsn')} value={ispAsnDisplay} />
              </>
            ) : null}
            {/* Location - only show if available */}
            {locationDisplay ? (
              <>
                <CardDivider />
                <CardRow label={t('publicIp.location')} value={locationDisplay} />
              </>
            ) : null}
            {/* Last checked */}
            {ipData.lastChecked ? (
              <>
                <CardDivider />
                <CardRow
                  label={t('publicIp.lastChecked')}
                  value={formatLastChecked(ipData.lastChecked, locale, t('publicIp.notAvailable'))}
                />
              </>
            ) : null}
            {/* Error if any */}
            {ipData.error ? (
              <>
                <CardDivider />
                <p className="caption text-status-error">{ipData.error}</p>
              </>
            ) : null}
            {/* IP History - collapsible section */}
            {hasHistory ? (
              <>
                <CardDivider />
                <CollapsibleSection
                  title={t('publicIp.history')}
                  count={ipData.history?.length}
                  variant="compact"
                  defaultOpen={false}
                >
                  <div className="stack-sm">
                    {ipData.history?.map((entry, index) => {
                      const entryLocation = formatLocation(entry.city, undefined, entry.country);
                      return (
                        <div key={`${entry.ip}-${index}`} className="flex flex-col gap-0.5">
                          <div className="flex justify-between items-center">
                            <span className="body-small font-mono text-text-primary">
                              {entry.ip}
                            </span>
                            <span className="caption text-text-muted">
                              {formatDateRange(entry.firstSeen, entry.lastSeen, locale)}
                            </span>
                          </div>
                          {entryLocation ? (
                            <span className="caption text-text-muted">{entryLocation}</span>
                          ) : null}
                        </div>
                      );
                    })}
                  </div>
                </CollapsibleSection>
              </>
            ) : null}
          </>
        );
      }}
    </BaseCard>
  );
}
