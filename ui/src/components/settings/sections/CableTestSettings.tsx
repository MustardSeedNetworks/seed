import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { Info } from '../../ui/Icons';
/**
 * CableTestSettings Component
 *
 * Purpose: Configure cable test (TDR) settings.
 * Allows users to enable/disable cable testing and configure test behavior.
 *
 * Key Features:
 * - Enable/disable cable test card
 * - Auto-run on link down option
 * - TDR support status display
 * - AutoSaveIndicator for save status
 *
 * Note: Length unit is controlled by global Display Options (unitSystem).
 *
 * Dependencies: CollapsibleSection, AutoSaveIndicator, theme utilities
 * State: Manages cable test configuration settings
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { Checkbox } from '@mustardseednetworks/ui-shared/Checkbox';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import type { TFunction } from 'i18next';
import type React from 'react';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../../api';
import { useRole } from '../../../contexts/RoleContext';
import { LogComponents, logger } from '../../../lib/logger';
import {
  cn,
  icon as iconTokens,
  layout,
  radius,
  spacing,
  status as statusColor,
} from '../../../styles/theme';
import type {
  CableTestSettings as CableTestSettingsType,
  SaveStatus,
} from '../../../types/settings';
import { ApiActionError } from '../../ui/ApiActionError';
import { Cable } from '../../ui/Icons';
import { AutoSaveIndicator } from './AutoSaveIndicator';

interface CableTestSettingsProps {
  cableTestSettings: CableTestSettingsType;
  setCableTestSettings: React.Dispatch<React.SetStateAction<CableTestSettingsType>>;
  cableTestStatus: SaveStatus;
}

interface TdrSupportStatus {
  supported: boolean;
  driver?: string;
  message?: string;
}

/** One entry of the platform capability report carried by GET /api/v1/status. */
interface CapabilityEntry {
  capability: string;
  title: string;
  level: string;
  note?: string;
}

/**
 * tdrSupportFromCapabilities reads TDR support out of the platform capability
 * report (#749/#750), which is the canonical answer to "can this host do it".
 *
 * This used to GET /api/v1/telemetry/cable/support, a route that has never been
 * registered, so every response was a 404 and support always read as
 * unavailable — on Linux hosts that do support TDR as much as anywhere else.
 * The only cable route is GET /api/v1/telemetry/cable, which runs a test rather
 * than reporting whether one is possible.
 */
function tdrSupportFromCapabilities(
  entries: readonly CapabilityEntry[] | undefined,
  t: TFunction<['settings', 'errors']>,
): TdrSupportStatus {
  const entry = entries?.find((candidate) => candidate.capability === 'cable_diagnostics');
  if (!entry) {
    return { supported: false, message: t('cableTest.notReported') };
  }

  return {
    supported: entry.level === 'full',
    message: entry.level === 'full' ? undefined : entry.note,
  };
}

const logUnexpected = (err: unknown): void => {
  logger.error(LogComponents.CABLE, 'Unexpected cable test support failure', err);
};

/**
 * Settings section for cable test (TDR) configuration.
 */
export function CableTestSettings({
  cableTestSettings,
  setCableTestSettings,
  cableTestStatus,
}: CableTestSettingsProps): React.ReactElement {
  const { t } = useTranslation(['settings', 'errors']);
  // Per-control rather than a read-only fieldset: the support Refresh below
  // is a read, and a disabled fieldset would take it with the checkbox.
  const { canWrite } = useRole();
  const [tdrSupport, setTdrSupport] = useState<TdrSupportStatus | null>(null);
  const [checkingSupport, setCheckingSupport] = useState(false);
  const [supportError, setSupportError] = useState<ActionErrorValue | null>(null);

  // Check TDR support on mount
  const checkTdrSupport = async (): Promise<void> => {
    setCheckingSupport(true);
    setSupportError(null);
    try {
      const status = await api.get<{ capabilities?: CapabilityEntry[] }>('/api/v1/status');
      setTdrSupport(tdrSupportFromCapabilities(status.capabilities, t));
    } catch (err) {
      setTdrSupport({ supported: false });
      setSupportError(toApiError(err));
    }
    setCheckingSupport(false);
  };

  useEffect((): void => {
    checkTdrSupport().catch(logUnexpected);
  }, [checkTdrSupport]);

  // Helper functions to avoid nested ternaries
  const getStatusIndicatorClass = (): string => {
    if (checkingSupport) {
      return 'bg-status-warning animate-pulse';
    }
    if (tdrSupport?.supported) {
      return statusColor.bg.success;
    }
    return 'bg-text-muted';
  };

  const getStatusLabel = (): string => {
    if (checkingSupport) {
      return t('cableTest.checkingSupport');
    }
    if (tdrSupport?.supported) {
      return t('cableTest.supported');
    }
    return t('cableTest.notSupported');
  };

  return (
    <CollapsibleSection
      title={
        <div className={layout.inline.default}>
          <Cable className={iconTokens.size.sm} />
          <span>{t('sections.cableTest')}</span>
          <AutoSaveIndicator status={cableTestStatus} />
        </div>
      }
      defaultOpen={false}
    >
      <div className="stack">
        {/* TDR Support Status */}
        <div
          className={cn(
            spacing.pad.sm,
            radius.lg,
            'border',
            tdrSupport?.supported
              ? 'bg-status-success/10 border-status-success/30'
              : 'bg-surface-base border-surface-border',
          )}
        >
          <div className={layout.flex.between}>
            <div className={layout.inline.default}>
              <div className={cn('w-2 h-2', radius.full, getStatusIndicatorClass())} />
              <span className="body-small font-medium text-text-primary">{getStatusLabel()}</span>
            </div>
            <button
              type="button"
              onClick={(): void => {
                checkTdrSupport().catch(logUnexpected);
              }}
              disabled={checkingSupport}
              className="caption text-text-muted hover:text-text-primary"
            >
              {checkingSupport ? '...' : t('common.refresh')}
            </button>
          </div>
          {tdrSupport?.driver ? (
            <p className={cn('caption text-text-muted', spacing.margin.top.tight)}>
              {t('cableTest.driver')}: {tdrSupport.driver}
            </p>
          ) : null}
          {!tdrSupport?.supported && tdrSupport?.message ? (
            <p className={cn('caption text-text-muted', spacing.margin.top.tight)}>
              {tdrSupport.message}
            </p>
          ) : null}
          <ApiActionError
            error={supportError}
            onRetry={checkTdrSupport}
            data-testid="cable-support-action-error"
          />
        </div>

        {/* Enable Cable Test Card */}
        <div
          className={cn(
            spacing.pad.sm,
            'bg-surface-base',
            radius.default,
            'border border-surface-border',
          )}
        >
          <Tooltip text={canWrite ? undefined : t('common.readOnly')}>
            {(description) => (
              <span className="flex items-start gap-2">
                <Checkbox
                  id="cable-test-card-enabled"
                  label={t('cableTest.enableCard')}
                  description={t('cableTest.enableCardDesc')}
                  aria-describedby={description['aria-describedby']}
                  onClick={description.onClick}
                  checked={cableTestSettings.enabled}
                  onChange={(enabled): void =>
                    setCableTestSettings((prev) => ({ ...prev, enabled }))
                  }
                  disabled={!canWrite}
                />
                {!canWrite ? (
                  <button
                    type="button"
                    {...description}
                    aria-label={t('common.readOnly')}
                    onClick={(event) => event.preventDefault()}
                    className="inline-flex text-text-muted rounded focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand-primary"
                  >
                    <Info className="h-4 w-4" aria-hidden="true" />
                  </button>
                ) : null}
              </span>
            )}
          </Tooltip>
        </div>

        {/* Auto-Run on Link Down */}
        {/* Note: Auto-run is automatic when link down + PHY supports TDR - no toggle needed */}
        <p className={cn('caption text-text-muted', spacing.margin.top.inline)}>
          {t('cableTest.tdrNote')}
        </p>
      </div>
    </CollapsibleSection>
  );
}
