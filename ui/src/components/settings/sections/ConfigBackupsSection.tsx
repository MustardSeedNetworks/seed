import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
/**
 * ConfigBackupsSection Component
 *
 * Purpose: Settings panel for configuration backup and restore functionality.
 * Allows users to create, list, restore, and delete configuration backups.
 *
 * Key Features:
 * - List backups: Shows available configuration backups with timestamps
 * - Create backup: Button to create a manual backup of current config
 * - Restore backup: Ability to restore config from any backup
 * - Delete backup: Remove unwanted backups
 * - Version info: Shows current and latest config version
 * - Confirmation dialog: Prevents accidental restores
 *
 * Usage:
 * ```typescript
 * <ConfigBackupsSection />
 * ```
 *
 * Dependencies: CollapsibleSection, getAuthHeaders, theme tokens
 * State: backups list, loading states, error messages
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import type React from 'react';
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../../api';
import { useRole } from '../../../contexts/RoleContext';
import { formatBytes } from '../../../lib/format';
import { LogComponents, logger } from '../../../lib/logger';
import { button, cn, icon as iconTokens, layout, radius, spacing } from '../../../styles/theme';
import type { BackupInfo } from '../../../types/generated/backup-list-response';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';

export type { BackupInfo };

interface ConfigVersion {
  current: number;
  latest: number;
  needsMigration: boolean;
}

const logUnexpected = (err: unknown): void => {
  logger.error(LogComponents.CONFIG, 'Unexpected config backup failure', err);
};

/**
 * Settings section for configuration backup and restore.
 */
export function ConfigBackupsSection(): React.ReactElement {
  const { t } = useTranslation('settings');
  const { canWrite, isAdmin } = useRole();
  const [backups, setBackups] = useState<BackupInfo[]>([]);
  const [version, setVersion] = useState<ConfigVersion | null>(null);
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState<ActionErrorValue | null>(null);
  const [restoreConfirm, setRestoreConfirm] = useState<string | null>(null);
  const [actionLoading, setActionLoading] = useState<string | null>(null);
  const action = useApiActionError([backups, restoreConfirm]);

  // Explicit memo: the effect below must not re-run when `action` changes.
  const fetchBackups = useCallback(async (): Promise<void> => {
    setLoading(true);
    setLoadError(null);
    try {
      const [backupsRes, versionRes] = await Promise.all([
        api.get<{ backups?: BackupInfo[] }>('/api/v1/config/backups'),
        api.get<ConfigVersion>('/api/v1/config/version'),
      ]);
      setBackups(backupsRes.backups ?? []);
      setVersion(versionRes);
    } catch (err) {
      setLoadError(toApiError(err));
    }
    setLoading(false);
  }, []);

  useEffect((): void => {
    fetchBackups().catch((err: unknown) => {
      logger.error(LogComponents.CONFIG, 'Unexpected failure loading config backups', err);
    });
  }, [fetchBackups]);

  const createBackup = async (): Promise<void> => {
    setActionLoading('create');
    const result = await action.run(() => api.post('/api/v1/config/backup'));
    if (result.ok) {
      await fetchBackups();
    }
    setActionLoading(null);
  };

  const restoreBackup = async (backupName: string): Promise<void> => {
    setActionLoading(backupName);
    const result = await action.run(() => api.post('/api/v1/config/restore', { backupName }));
    if (result.ok) {
      setRestoreConfirm(null);
      // Reload page to apply restored config
      window.location.reload();
    }
    setActionLoading(null);
  };

  const deleteBackup = async (backupName: string): Promise<void> => {
    setActionLoading(backupName);
    const result = await action.run(() =>
      api.delete(`/api/v1/config/backup/delete?name=${encodeURIComponent(backupName)}`),
    );
    if (result.ok) {
      await fetchBackups();
    }
    setActionLoading(null);
  };

  const formatDate = (dateStr: string): string => {
    try {
      return new Date(dateStr).toLocaleString();
    } catch {
      return dateStr;
    }
  };

  // Helper function to render backups list content based on loading/data state
  const renderBackupsContent = (): React.ReactElement => {
    if (loading) {
      return <p className="caption text-text-muted">{t('configBackups.loading')}</p>;
    }
    if (backups.length === 0) {
      return <p className="caption text-text-muted">{t('configBackups.noBackups')}</p>;
    }
    return (
      <div className="stack-xs">
        <p className="caption text-text-muted">
          {t('configBackups.available', { count: backups.length })}
        </p>
        {backups.map((backup) => (
          <div
            key={backup.name}
            className={cn(
              spacing.pad.sm,
              'bg-surface-base',
              radius.default,
              'border border-surface-border',
            )}
          >
            <div className={layout.flex.between}>
              <div>
                <p className="body-small text-text-primary font-medium">
                  {formatDate(backup.createdAt)}
                </p>
                <p className="caption text-text-muted">
                  {formatBytes(backup.size)} • v{backup.version || '?'}
                </p>
              </div>
              <div className={cn('flex', spacing.gap.compact)}>
                {restoreConfirm === backup.name ? (
                  <>
                    <button
                      type="button"
                      onClick={(): void => {
                        restoreBackup(backup.name).catch(logUnexpected);
                      }}
                      disabled={!!actionLoading}
                      className={cn(
                        spacing.chip.sm,
                        radius.md,
                        'bg-status-warning text-text-inverse caption hover:opacity-90 disabled:control-disabled',
                      )}
                    >
                      {actionLoading === backup.name
                        ? t('configBackups.restoring')
                        : t('configBackups.confirm')}
                    </button>
                    <button
                      type="button"
                      onClick={(): void => setRestoreConfirm(null)}
                      disabled={!!actionLoading}
                      className={cn(
                        spacing.chip.sm,
                        radius.md,
                        'border border-surface-border caption text-text-muted hover:text-text-primary disabled:control-disabled',
                      )}
                    >
                      {t('configBackups.cancel')}
                    </button>
                  </>
                ) : (
                  <>
                    <Tooltip
                      text={
                        isAdmin
                          ? t('configBackups.restoreTooltip')
                          : t('configBackups.restoreNeedsAdmin')
                      }
                    >
                      <button
                        type="button"
                        onClick={(): void => setRestoreConfirm(backup.name)}
                        disabled={!!actionLoading || !isAdmin}
                        className={cn(
                          spacing.chip.sm,
                          radius.md,
                          'border border-surface-border caption text-text-muted hover:text-text-primary disabled:control-disabled aria-disabled:control-disabled',
                        )}
                      >
                        {t('configBackups.restore')}
                      </button>
                    </Tooltip>
                    <Tooltip text={t('configBackups.deleteTooltip')}>
                      <button
                        type="button"
                        onClick={(): void => {
                          deleteBackup(backup.name).catch(logUnexpected);
                        }}
                        disabled={!!actionLoading}
                        className={cn(
                          spacing.chip.sm,
                          radius.md,
                          'border border-status-error caption text-status-error hover:bg-status-error hover:text-text-inverse disabled:control-disabled',
                        )}
                      >
                        {actionLoading === backup.name ? '...' : t('configBackups.delete')}
                      </button>
                    </Tooltip>
                  </>
                )}
              </div>
            </div>
          </div>
        ))}
      </div>
    );
  };

  return (
    <CollapsibleSection
      title={
        <div className={layout.inline.default}>
          <svg
            className={iconTokens.size.sm}
            fill="none"
            stroke="currentColor"
            viewBox="0 0 24 24"
            aria-hidden="true"
          >
            <path
              strokeLinecap="round"
              strokeLinejoin="round"
              strokeWidth={2}
              d="M8 7v8a2 2 0 002 2h6M8 7V5a2 2 0 012-2h4.586a1 1 0 01.707.293l4.414 4.414a1 1 0 01.293.707V15a2 2 0 01-2 2h-2M8 7H6a2 2 0 00-2 2v10a2 2 0 002 2h8a2 2 0 002-2v-2"
            />
          </svg>
          <span>{t('configBackups.title')}</span>
        </div>
      }
      readOnlyReason={canWrite ? undefined : t('common.readOnly')}
    >
      <div className="stack-sm">
        {/* Version Info */}
        {version ? (
          <div
            className={cn(
              layout.flex.between,
              spacing.pad.sm,
              'bg-surface-base',
              radius.default,
              'border border-surface-border',
            )}
          >
            <span className="body-small text-text-muted">{t('configBackups.version')}</span>
            <span className="body-small text-text-primary">
              v{version.current}
              {version.needsMigration ? (
                <span className="ml-inline text-status-warning">
                  ({t('configBackups.needsMigration')})
                </span>
              ) : null}
            </span>
          </div>
        ) : null}

        {/* Create Backup Button */}
        <button
          type="button"
          onClick={(): void => {
            createBackup().catch(logUnexpected);
          }}
          disabled={actionLoading === 'create'}
          className={cn(
            'w-full',
            button.size.md,
            'bg-brand-primary text-on-brand',
            radius.md,
            'font-medium hover:bg-brand-accent transition-colors flex-center',
            spacing.gap.compact,
            'touch-manipulation disabled:control-disabled',
          )}
        >
          {actionLoading === 'create' ? (
            t('configBackups.creating')
          ) : (
            <>
              <svg
                className={iconTokens.size.sm}
                fill="none"
                stroke="currentColor"
                viewBox="0 0 24 24"
                aria-hidden="true"
              >
                <path
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth={2}
                  d="M12 4v16m8-8H4"
                />
              </svg>
              {t('configBackups.createBackup')}
            </>
          )}
        </button>

        <ApiActionError
          error={loadError}
          onRetry={fetchBackups}
          data-testid="config-backups-load-error"
        />
        <ApiActionError error={action.error} data-testid="config-backups-action-error" />

        {/* Backups List */}
        {renderBackupsContent()}

        <p className={cn('caption text-text-muted', spacing.margin.top.inline)}>
          {t('configBackups.description')}
        </p>
      </div>
    </CollapsibleSection>
  );
}
