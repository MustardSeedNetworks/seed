// biome-ignore-all lint/complexity/noExcessiveCognitiveComplexity: Complex component

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { accessibleNameIncluding } from '@mustardseednetworks/ui-shared/accessibleName';
import { Card, CardValue } from '@mustardseednetworks/ui-shared/Card';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import type React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type CardStatus, useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { useEnginePhase } from '../../hooks/useEnginePhase';
import { useEngineScan } from '../../hooks/useEngineScan';
import { useNetworkDiscoveryAutoScan } from '../../hooks/useNetworkDiscoveryAutoScan';
import { LogComponents, logger } from '../../lib/logger';
import { button, cn, icon as iconTokens, radius, spacing } from '../../styles/theme';
import { ApiActionError } from '../ui/ApiActionError';
import { Maximize2, RefreshCw, ScanSearch } from '../ui/Icons';
import { DiscoveryEmptyState, discoveryPhase } from './DiscoveryEmptyState';
import { DiscoveryModal } from './DiscoveryModal';
import { LearnedNetworksNotice } from './LearnedNetworksNotice';
import { categorizeDevices, DiscoverySummary } from './NetworkDiscoveryCardHelpers';
import type { NetworkDiscoveryData as _NetworkDiscoveryData } from './networkDiscoveryCardTypes';

// Re-export public types so existing import paths still resolve.
export type {
  CDPDeviceInfo,
  DeepScanResult,
  DeviceProfile,
  DiscoveredDevice,
  DiscoveryMethod,
  DiscoveryStatus,
  EDPDeviceInfo,
  HTTPInfo,
  LLDPDeviceInfo,
  NDPDeviceInfo,
  NetworkDiscoveryData,
  OpenPort,
  PortScanResult,
  SNMPEntity,
  SNMPFullData,
  SNMPInterface,
  SNMPIPAddress,
  SNMPVLAN,
  SystemInfo,
} from './networkDiscoveryCardTypes';

/**
 * ScanErrors renders every failed way a scan can end: the device scan
 * (`scan-action-error`), the engine-scan job (`engine-scan-action-error`) and
 * an operator-started port scan (`deep-scan-action-error`). Each stays until
 * the next attempt starts.
 */
function ScanErrors({
  scanError,
  engineError,
  deepScanError,
  onScan,
  onRetryEngine,
}: {
  scanError: ActionErrorValue | null | undefined;
  engineError: ActionErrorValue | null;
  deepScanError: ActionErrorValue | null;
  onScan: (() => void) | undefined;
  onRetryEngine: () => void;
}): React.ReactElement | null {
  if (!(scanError || engineError || deepScanError)) {
    return null;
  }
  return (
    <div className={cn(spacing.margin.top.heading, 'space-y-2')}>
      <ApiActionError error={scanError ?? null} onRetry={onScan} data-testid="scan-action-error" />
      <ApiActionError
        error={engineError}
        onRetry={onRetryEngine}
        data-testid="engine-scan-action-error"
      />
      <ApiActionError error={deepScanError} data-testid="deep-scan-action-error" />
    </div>
  );
}

interface NetworkDiscoveryCardProps {
  data: _NetworkDiscoveryData | null;
  loading?: boolean;
  /** Why the most recent scan attempt failed, if it did (#2394). */
  scanError?: ActionErrorValue | null;
  onScan?: () => void;
  /**
   * Whether device discovery is switched on (#2674). The card renders either
   * way: a card that hides itself when discovery is off is why an install with
   * nothing switched on had no page that said so.
   */
  discoveryEnabled?: boolean;
  /** Opens the settings drawer, so an empty state can offer the options. */
  onOpenSettings?: () => void;
}

export function NetworkDiscoveryCard({
  data,
  loading,
  scanError,
  onScan,
  discoveryEnabled = true,
  onOpenSettings,
}: NetworkDiscoveryCardProps): React.ReactElement | null {
  const { t } = useTranslation('cards');
  const statusLabel = useCardStatusLabel();
  // Search and sort state lived here when the card embedded a sortable
  // device table; those rows now live entirely inside DiscoveryModal.

  // Discovery scan via the unified jobs spine: an engine-scan job
  // (useEngineScan) drives lifecycle + progress %, and the engine event bus
  // (useEnginePhase) supplies the current phase name.
  const { running, status: scanStatus, startScan, cancelScan } = useEngineScan();
  const { phase: scanPhase } = useEnginePhase();
  const engineError = scanStatus.error;
  const retryEngineScan = (): void => {
    startScan().catch((err: unknown) => {
      logger.error(LogComponents.DISCOVERY, 'Engine scan retry failed', err);
    });
  };

  // Auto-scan + vuln-scan orchestration lives in its own hook
  const { handleDeepScan, deepScanError } = useNetworkDiscoveryAutoScan(data);

  // Full-screen modal state
  const [isModalOpen, setIsModalOpen] = useState(false);

  // Extract data with safe defaults (must come before any hooks to avoid conditional hook calls)
  const rawDevices = data?.devices;
  const status = data?.status;
  // Ensure devices is an array (defensive check for malformed API responses)
  const devices = Array.isArray(rawDevices) ? rawDevices : [];
  const deviceCount = devices.length;

  // filteredDevices + sortedDevices were used by the now-deleted _localDevices /
  // _extendedDevices sections. All sorting/filtering now lives inside
  // DiscoveryModal where the full table renders. The IP-numeric sort
  // helper moved there too.

  // Early returns for loading/error states (after all hooks)
  // Fixes #674: Enable live regions for dynamic content updates
  if (loading) {
    return (
      <Card
        data-testid="card"
        title={t('discovery.title')}
        icon={<ScanSearch className={iconTokens.size.md} />}
        status="loading"
        statusLabel={statusLabel('loading')}
        liveRegion
        aria-label={t('discovery.ariaScanning')}
      >
        <CardValue value={t('discovery.scanning')} size="lg" />
      </Card>
    );
  }

  if (!(data && status)) {
    return (
      <Card
        data-testid="card"
        title={t('discovery.title')}
        icon={<ScanSearch className={iconTokens.size.md} />}
        status={scanError ? 'error' : 'unknown'}
        statusLabel={statusLabel(scanError ? 'error' : 'unknown')}
        liveRegion
        aria-label={t('discovery.ariaNoData')}
      >
        <LearnedNetworksNotice />
        <DiscoveryEmptyState
          phase={discoveryPhase(discoveryEnabled, null)}
          onOpenSettings={onOpenSettings}
        />
        {onScan && discoveryEnabled ? (
          <button
            type="button"
            onClick={onScan}
            className={cn(
              spacing.margin.top.heading,
              'w-full',
              button.size.md,
              'bg-brand-primary text-on-brand',
              radius.md,
              'hover:bg-brand-primary/90 transition-colors font-medium body-small',
            )}
            aria-label={accessibleNameIncluding(
              t('discovery.startScanAria'),
              t('discovery.startScan'),
            )}
            data-testid="discovery-scan-button"
          >
            {t('discovery.startScan')}
          </button>
        ) : null}
        <ScanErrors
          scanError={scanError}
          engineError={null}
          deepScanError={null}
          onScan={onScan}
          onRetryEngine={retryEngineScan}
        />
      </Card>
    );
  }

  // Categorize devices for summary
  const categories = categorizeDevices(devices);

  const getOverallStatus = (): CardStatus => {
    if (status.scanning || running) {
      return 'loading';
    }
    if (scanError) {
      return 'error';
    }
    if (deviceCount === 0) {
      return 'warning';
    }
    return 'success';
  };

  const cardStatus = getOverallStatus();

  return (
    <Card
      title={t('discovery.title')}
      icon={<ScanSearch className={iconTokens.size.md} />}
      status={cardStatus}
      statusLabel={statusLabel(cardStatus)}
      liveRegion
      aria-label={t('discovery.ariaDevicesFound', { count: deviceCount })}
      headerAction={
        <div className="flex items-center gap-compact">
          {/* Full Screen button */}
          <Tooltip text={t('discovery.fullScreen')}>
            <button
              type="button"
              onClick={(): void => setIsModalOpen(true)}
              data-testid="discovery-card-maximize"
              className={cn(
                'p-1.5',
                'bg-surface-hover text-text-secondary',
                radius.md,
                'hover:bg-surface-border hover:text-text-primary transition-colors flex-center cursor-pointer',
              )}
              aria-label={t('discovery.openFullScreen')}
            >
              <Maximize2 className={iconTokens.size.sm} aria-hidden="true" />
            </button>
          </Tooltip>

          {/* Scan button */}
          <button
            type="button"
            onClick={(): void => {
              // Submit an engine-scan job (name resolution + service
              // discovery at quick intensity) via the unified jobs spine.
              // The hook's default params encode the prior pipeline config.
              retryEngineScan();
              // Also call onScan for backwards compatibility.
              onScan?.();
            }}
            disabled={status.scanning || running}
            className={cn(
              spacing.chip.sm,
              'bg-brand-primary text-on-brand',
              radius.md,
              'hover:bg-brand-primary/90 transition-colors font-medium caption disabled:control-disabled disabled:cursor-not-allowed flex items-center',
              spacing.inline.sm,
            )}
            aria-label={accessibleNameIncluding(
              status.scanning || running
                ? t('discovery.scanningNetwork')
                : t('discovery.startNetworkScan'),
              t('discovery.scan'),
            )}
            data-testid="discovery-scan-button"
          >
            {status.scanning || running ? (
              <>
                <RefreshCw className={cn(iconTokens.size.xs, 'animate-spin')} aria-hidden="true" />
                {t('discovery.scan')}
              </>
            ) : (
              t('discovery.scan')
            )}
          </button>
        </div>
      }
    >
      {/* A learned network is asked about here, where the operator looks at what
          discovery found, rather than only as a disabled row in Settings. */}
      <LearnedNetworksNotice />
      {/* Discovery Summary - Minimal view showing status, subnet, device count, and categories */}
      <DiscoverySummary
        status={status}
        deviceCount={deviceCount}
        categories={categories}
        scanRunning={running}
        scanPercent={scanStatus.percentComplete}
        scanPhase={scanPhase}
        onCancelScan={(): void => {
          cancelScan().catch((err: unknown) => {
            logger.error(LogComponents.DISCOVERY, 'Engine scan cancel failed', err);
          });
        }}
        t={t}
      />
      <ScanErrors
        scanError={scanError}
        engineError={engineError}
        deepScanError={deepScanError}
        onScan={onScan}
        onRetryEngine={retryEngineScan}
      />
      {deviceCount === 0 && !status.scanning && !running ? (
        <DiscoveryEmptyState
          phase={discoveryPhase(discoveryEnabled, status)}
          onOpenSettings={onOpenSettings}
        />
      ) : null}
      {/* Full Screen Discovery Modal */}
      <DiscoveryModal
        isOpen={isModalOpen}
        onClose={(): void => setIsModalOpen(false)}
        data={data}
        onScan={onScan}
        onDeepScan={handleDeepScan}
      />
    </Card>
  );
}
