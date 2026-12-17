/**
 * The HTTP half of the thresholds settings section — total request budget plus
 * the four timing phases (DNS, TCP, TLS, TTFB).
 *
 * Split out of `ThresholdsSettings` so that file could take the viewer
 * read-only gate (#2467): it sat on the shrink-only size baseline, and the gate
 * could not be added to a file that may not grow. No behaviour change.
 */

import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import type React from 'react';
import { useTranslation } from 'react-i18next';
import { cn, icon as iconTokens, layout, radius, spacing } from '../../../styles/theme';
import type { ThresholdSettings } from '../../../types/generated/settings-response';
import { Info } from '../../ui/Icons';

interface ThresholdsHttpSectionProps {
  thresholds: ThresholdSettings;
  setThresholds: React.Dispatch<React.SetStateAction<ThresholdSettings>>;
  /** The parent's category updater; the total-request row writes `customHttp`. */
  updateThreshold: (
    category: keyof Omit<ThresholdSettings, 'httpTimings'>,
    level: 'good' | 'warning',
    value: number,
  ) => void;
}

export function ThresholdsHttpSection({
  thresholds,
  setThresholds,
  updateThreshold,
}: ThresholdsHttpSectionProps) {
  const { t } = useTranslation(['settings', 'help']);

  // Type-safe HTTP timing phase getter
  function getHttpTimingPhase(
    httpTimings: ThresholdSettings['httpTimings'],
    phase: keyof ThresholdSettings['httpTimings'],
  ): { good: number; warning: number } {
    switch (phase) {
      case 'dns':
        return httpTimings.dns;
      case 'tcp':
        return httpTimings.tcp;
      case 'tls':
        return httpTimings.tls;
      case 'ttfb':
        return httpTimings.ttfb;
      default:
        return httpTimings.dns;
    }
  }

  const updateHttpTimingThreshold = (
    phase: keyof ThresholdSettings['httpTimings'],
    level: 'good' | 'warning',
    value: number,
  ): void => {
    setThresholds((prev) => {
      const current = getHttpTimingPhase(prev.httpTimings, phase);
      const updated =
        level === 'good' ? { ...current, good: value } : { ...current, warning: value };
      return {
        ...prev,
        httpTimings: { ...prev.httpTimings, [phase]: updated },
      };
    });
  };

  return (
    <div
      className={cn(spacing.pad.sm, 'bg-surface-base', radius.md, 'border border-surface-border')}
    >
      <span
        className={cn(
          'body-small font-medium text-text-primary block',
          spacing.margin.bottom.inline,
        )}
      >
        {t('thresholds.httpThresholds')}
      </span>

      {/* Total */}
      <div className={spacing.margin.bottom.heading}>
        <div className={cn(layout.inline.tight, spacing.margin.bottom.inline)}>
          <span className="caption font-medium text-text-primary">
            {t('thresholds.totalResponseTime')}
          </span>
          <Tooltip text={t('help:thresholds.httpTotal')} side="top">
            <button
              type="button"
              aria-label={t('help:thresholds.httpTotal')}
              className="inline-flex rounded focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand-primary"
            >
              <Info
                className={cn(
                  iconTokens.size.xs,
                  'text-text-muted hover:text-text-secondary cursor-help',
                )}
              />
            </button>
          </Tooltip>
        </div>
        <div className={cn('grid grid-cols-2', spacing.gap.compact)}>
          <FormField id="http-total-good" label={t('thresholds.goodLess')}>
            {(control) => (
              <Input
                {...control}
                type="number"
                value={thresholds.customHttp.good}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateThreshold('customHttp', 'good', Number(e.target.value))
                }
              />
            )}
          </FormField>
          <FormField id="http-total-warning" label={t('thresholds.warningLess')}>
            {(control) => (
              <Input
                {...control}
                type="number"
                value={thresholds.customHttp.warning}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateThreshold('customHttp', 'warning', Number(e.target.value))
                }
              />
            )}
          </FormField>
        </div>
      </div>

      <p
        className={cn(
          'caption text-text-muted',
          spacing.margin.bottom.heading,
          'border-t border-surface-border',
          spacing.pad.sm,
        )}
      >
        {t('thresholds.perPhaseThresholds')}
      </p>

      {/* DNS */}
      <div className={spacing.margin.bottom.heading}>
        <div className={cn(layout.inline.tight, spacing.margin.bottom.inline)}>
          <span className="caption font-medium text-text-primary">
            {t('thresholds.dnsLookupPhase')}
          </span>
          <Tooltip text={t('help:thresholds.httpDns')} side="top">
            <button
              type="button"
              aria-label={t('help:thresholds.httpDns')}
              className="inline-flex rounded focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand-primary"
            >
              <Info
                className={cn(
                  iconTokens.size.xs,
                  'text-text-muted hover:text-text-secondary cursor-help',
                )}
              />
            </button>
          </Tooltip>
        </div>
        <div className={cn('grid grid-cols-2', spacing.gap.compact)}>
          <FormField id="http-dns-good" label={t('thresholds.goodLess')}>
            {(control) => (
              <Input
                {...control}
                type="number"
                value={thresholds.httpTimings.dns.good}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateHttpTimingThreshold('dns', 'good', Number(e.target.value))
                }
              />
            )}
          </FormField>
          <FormField id="http-dns-warning" label={t('thresholds.warningLess')}>
            {(control) => (
              <Input
                {...control}
                type="number"
                value={thresholds.httpTimings.dns.warning}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateHttpTimingThreshold('dns', 'warning', Number(e.target.value))
                }
              />
            )}
          </FormField>
        </div>
      </div>

      {/* TCP */}
      <div className={spacing.margin.bottom.heading}>
        <div className={cn(layout.inline.tight, spacing.margin.bottom.inline)}>
          <span className="caption font-medium text-text-primary">
            {t('thresholds.tcpConnect')}
          </span>
          <Tooltip text={t('help:thresholds.httpTcp')} side="top">
            <button
              type="button"
              aria-label={t('help:thresholds.httpTcp')}
              className="inline-flex rounded focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand-primary"
            >
              <Info
                className={cn(
                  iconTokens.size.xs,
                  'text-text-muted hover:text-text-secondary cursor-help',
                )}
              />
            </button>
          </Tooltip>
        </div>
        <div className={cn('grid grid-cols-2', spacing.gap.compact)}>
          <FormField id="http-tcp-good" label={t('thresholds.goodLess')}>
            {(control) => (
              <Input
                {...control}
                type="number"
                value={thresholds.httpTimings.tcp.good}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateHttpTimingThreshold('tcp', 'good', Number(e.target.value))
                }
              />
            )}
          </FormField>
          <FormField id="http-tcp-warning" label={t('thresholds.warningLess')}>
            {(control) => (
              <Input
                {...control}
                type="number"
                value={thresholds.httpTimings.tcp.warning}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateHttpTimingThreshold('tcp', 'warning', Number(e.target.value))
                }
              />
            )}
          </FormField>
        </div>
      </div>

      {/* TLS */}
      <div className={spacing.margin.bottom.heading}>
        <div className={cn(layout.inline.tight, spacing.margin.bottom.inline)}>
          <span className="caption font-medium text-text-primary">
            {t('thresholds.tlsHandshake')}
          </span>
          <Tooltip text={t('help:thresholds.httpTls')} side="top">
            <button
              type="button"
              aria-label={t('help:thresholds.httpTls')}
              className="inline-flex rounded focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand-primary"
            >
              <Info
                className={cn(
                  iconTokens.size.xs,
                  'text-text-muted hover:text-text-secondary cursor-help',
                )}
              />
            </button>
          </Tooltip>
        </div>
        <div className={cn('grid grid-cols-2', spacing.gap.compact)}>
          <FormField id="http-tls-good" label={t('thresholds.goodLess')}>
            {(control) => (
              <Input
                {...control}
                type="number"
                value={thresholds.httpTimings.tls.good}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateHttpTimingThreshold('tls', 'good', Number(e.target.value))
                }
              />
            )}
          </FormField>
          <FormField id="http-tls-warning" label={t('thresholds.warningLess')}>
            {(control) => (
              <Input
                {...control}
                type="number"
                value={thresholds.httpTimings.tls.warning}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateHttpTimingThreshold('tls', 'warning', Number(e.target.value))
                }
              />
            )}
          </FormField>
        </div>
      </div>

      {/* TTFB */}
      <div>
        <div className={cn(layout.inline.tight, spacing.margin.bottom.inline)}>
          <span className="caption font-medium text-text-primary">{t('thresholds.ttfb')}</span>
          <Tooltip text={t('help:thresholds.httpTtfb')} side="top">
            <button
              type="button"
              aria-label={t('help:thresholds.httpTtfb')}
              className="inline-flex rounded focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand-primary"
            >
              <Info
                className={cn(
                  iconTokens.size.xs,
                  'text-text-muted hover:text-text-secondary cursor-help',
                )}
              />
            </button>
          </Tooltip>
        </div>
        <div className={cn('grid grid-cols-2', spacing.gap.compact)}>
          <FormField id="http-ttfb-good" label={t('thresholds.goodLess')}>
            {(control) => (
              <Input
                {...control}
                type="number"
                value={thresholds.httpTimings.ttfb.good}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateHttpTimingThreshold('ttfb', 'good', Number(e.target.value))
                }
              />
            )}
          </FormField>
          <FormField id="http-ttfb-warning" label={t('thresholds.warningLess')}>
            {(control) => (
              <Input
                {...control}
                type="number"
                value={thresholds.httpTimings.ttfb.warning}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateHttpTimingThreshold('ttfb', 'warning', Number(e.target.value))
                }
              />
            )}
          </FormField>
        </div>
      </div>
    </div>
  );
}
