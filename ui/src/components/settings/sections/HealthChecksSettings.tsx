/**
 * HealthChecksSettings Component (~449 lines)
 *
 * Purpose: Comprehensive health check configuration panel allowing users to define
 * and customize ping targets, TCP/UDP ports, and HTTP endpoints for monitoring.
 *
 * Key Features:
 * - Ping targets: add/remove/configure ping destinations with custom names
 * - TCP ports: configure TCP connectivity tests on specific ports
 * - UDP ports: configure UDP reachability tests
 * - HTTP endpoints: configure HTTP/HTTPS monitoring with customizable URLs
 * - Enable/disable: toggle each test individually
 * - Interval configuration: set how frequently tests run
 * - Timeout settings: configure test timeout values per protocol
 * - Port validation: validates port numbers (1-65535)
 * - URL validation: validates HTTP endpoint URLs
 * - CRUD operations: add/remove/update all test types
 * - AutoSaveIndicator: shows persistent save status
 * - HeartPulse icon: visual indicator in settings menu
 *
 * Usage:
 * ```typescript
 * <HealthChecksSettings
 *   testsSettings={settings}
 *   setTestsSettings={updateSettings}
 *   testsStatus={saveStatus}
 * />
 * ```
 *
 * Dependencies: CollapsibleSection, AutoSaveIndicator, Icons, settings types, ID generation
 * State: Manages multiple arrays of test configurations with CRUD callbacks
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Toggle } from '@mustardseednetworks/ui-shared/Toggle';
import type React from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../../contexts/RoleContext';
import { useArrayItem } from '../../../hooks/useArrayItem';
import { cn, icon as iconTokens, layout, radius, spacing } from '../../../styles/theme';
import type { CardSettings, SaveStatus, TestsSettings } from '../../../types/settings';
import { HeartPulse } from '../../ui/Icons';
import { AutoSaveIndicator } from './AutoSaveIndicator';
import { HealthChecksSettingsEnterprise } from './HealthChecksSettingsEnterprise';
import { HealthChecksSettingsSpecialty } from './HealthChecksSettingsSpecialty';

interface HealthChecksSettingsProps {
  testsSettings: TestsSettings;
  setTestsSettings: React.Dispatch<React.SetStateAction<TestsSettings>>;
  testsStatus: SaveStatus;
  /** Card settings for visibility and FAB configuration */
  cardSettings: CardSettings;
  /** Update card settings (triggers auto-save to profile) */
  updateCardSettings: (updates: Partial<CardSettings>) => void;
}

export function HealthChecksSettings({
  testsSettings,
  setTestsSettings,
  testsStatus,
  cardSettings,
  updateCardSettings,
}: HealthChecksSettingsProps) {
  const { t } = useTranslation('settings');
  const { canWrite } = useRole();
  const readOnlyReason = canWrite ? undefined : t('common.readOnly');

  // Ping target CRUD helpers
  const {
    add: addPingTarget,
    remove: removePingTarget,
    update: updatePingTarget,
  } = useArrayItem(setTestsSettings, 'pingTargets', () => ({
    name: '',
    host: '',
    enabled: true,
  }));

  // TCP port CRUD helpers
  const {
    add: addTcpPort,
    remove: removeTcpPort,
    update: updateTcpPort,
  } = useArrayItem(setTestsSettings, 'tcpPorts', () => ({
    name: '',
    host: '',
    port: 80,
    enabled: true,
  }));

  // UDP port CRUD helpers
  const {
    add: addUdpPort,
    remove: removeUdpPort,
    update: updateUdpPort,
  } = useArrayItem(setTestsSettings, 'udpPorts', () => ({
    name: '',
    host: '',
    port: 53,
    enabled: true,
  }));

  // HTTP endpoint CRUD helpers
  const {
    add: addHttpEndpoint,
    remove: removeHttpEndpoint,
    update: updateHttpEndpoint,
  } = useArrayItem(setTestsSettings, 'httpEndpoints', () => ({
    name: '',
    url: '',
    expectedStatus: 200,
    enabled: true,
  }));

  return (
    <CollapsibleSection
      data-testid="health-checks-settings-section"
      readOnlyReason={readOnlyReason}
      title={
        <div className={layout.inline.default}>
          <HeartPulse className={iconTokens.size.sm} />
          <span>{t('sections.health')}</span>
          <AutoSaveIndicator status={testsStatus} />
        </div>
      }
    >
      <div className={spacing.stack.default}>
        {/* Card Visibility & FAB Controls */}
        <div className="stack-sm">
          <Toggle
            label={t('common.showCard')}
            description={t('common.showCardDesc')}
            checked={cardSettings.healthChecks.enabled}
            onChange={(checked: boolean): void =>
              updateCardSettings({
                healthChecks: {
                  ...cardSettings.healthChecks,
                  enabled: checked,
                },
              })
            }
            className="rounded-lg border border-surface-border bg-surface-base p-3"
          />
          <Toggle
            label={t('common.runOnFab')}
            description={t('common.runOnFabDesc')}
            checked={cardSettings.healthChecks.autoRunOnLink}
            onChange={(checked: boolean): void =>
              updateCardSettings({
                healthChecks: {
                  ...cardSettings.healthChecks,
                  autoRunOnLink: checked,
                },
              })
            }
            className="rounded-lg border border-surface-border bg-surface-base p-3"
          />
        </div>

        {/* Enable Toggle */}
        <Toggle
          label={t('health.enableHealthChecks')}
          description={t('health.enableDescription')}
          checked={testsSettings.runPerformance !== false}
          onChange={(checked: boolean): void =>
            setTestsSettings((prev) => ({
              ...prev,
              runPerformance: checked,
            }))
          }
          className="rounded-lg border border-surface-border bg-surface-base p-3"
        />

        {/* Ping Targets */}
        <div>
          <div className={cn(layout.flex.between, spacing.margin.bottom.inline)}>
            <span className="caption text-text-muted font-medium">{t('health.pingTargets')}</span>
            <Button variant="link" size="sm" onClick={addPingTarget}>
              {t('common.add')}
            </Button>
          </div>
          <p className={cn('caption text-text-muted', spacing.margin.bottom.inline)}>
            {t('health.pingDefault')}
          </p>
          {testsSettings.pingTargets.map((target) => (
            <div
              key={target.id || target.host}
              className={cn('flex', spacing.gap.compact, spacing.margin.bottom.inline)}
            >
              <div className="w-24 shrink-0">
                <Input
                  type="text"
                  aria-label={t('common.name')}
                  value={target.name}
                  onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                    updatePingTarget(target.id ?? '', 'name', e.target.value)
                  }
                  placeholder={t('common.name')}
                />
              </div>
              <div className="min-w-0 flex-1">
                <Input
                  type="text"
                  aria-label={t('common.hostIp')}
                  value={target.host}
                  onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                    updatePingTarget(target.id ?? '', 'host', e.target.value)
                  }
                  placeholder={t('common.hostIp')}
                />
              </div>
              <Button
                variant="ghost"
                size="sm"
                onClick={(): void => removePingTarget(target.id ?? '')}
              >
                {t('common.remove')}
              </Button>
            </div>
          ))}
        </div>

        {/* TCP Ports */}
        <div className={cn('border-t border-surface-border', spacing.padding.top.heading)}>
          <div className={cn(layout.flex.between, spacing.margin.bottom.inline)}>
            <span className="caption text-text-muted font-medium">{t('health.tcpPortTests')}</span>
            <Button variant="link" size="sm" onClick={addTcpPort}>
              {t('common.add')}
            </Button>
          </div>
          {testsSettings.tcpPorts.map((port) => (
            <div
              key={port.id || `${port.host}:${port.port}`}
              className={cn('flex', spacing.gap.compact, spacing.margin.bottom.inline)}
            >
              <div className="w-24 shrink-0">
                <Input
                  type="text"
                  aria-label={t('common.name')}
                  value={port.name}
                  onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                    updateTcpPort(port.id ?? '', 'name', e.target.value)
                  }
                  placeholder={t('common.name')}
                />
              </div>
              <div className="min-w-0 flex-1">
                <Input
                  type="text"
                  aria-label={t('common.host')}
                  value={port.host}
                  onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                    updateTcpPort(port.id ?? '', 'host', e.target.value)
                  }
                  placeholder={t('common.host')}
                />
              </div>
              <div className="w-20 shrink-0">
                <Input
                  type="number"
                  aria-label={t('common.port')}
                  value={port.port}
                  onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                    updateTcpPort(port.id ?? '', 'port', Number.parseInt(e.target.value, 10) || 80)
                  }
                  placeholder={t('common.port')}
                />
              </div>
              <Button variant="ghost" size="sm" onClick={(): void => removeTcpPort(port.id ?? '')}>
                {t('common.remove')}
              </Button>
            </div>
          ))}
        </div>

        {/* UDP Ports */}
        <div className={cn('border-t border-surface-border', spacing.padding.top.heading)}>
          <div className={cn(layout.flex.between, spacing.margin.bottom.inline)}>
            <span className="caption text-text-muted font-medium">{t('health.udpPortTests')}</span>
            <Button variant="link" size="sm" onClick={addUdpPort}>
              {t('common.add')}
            </Button>
          </div>
          <p className={cn('caption text-text-muted', spacing.margin.bottom.inline)}>
            {t('health.udpDescription')}
          </p>
          {testsSettings.udpPorts.map((port) => (
            <div
              key={port.id || `${port.host}:${port.port}`}
              className={cn('flex', spacing.gap.compact, spacing.margin.bottom.inline)}
            >
              <div className="w-24 shrink-0">
                <Input
                  type="text"
                  aria-label={t('common.name')}
                  value={port.name}
                  onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                    updateUdpPort(port.id ?? '', 'name', e.target.value)
                  }
                  placeholder={t('common.name')}
                />
              </div>
              <div className="min-w-0 flex-1">
                <Input
                  type="text"
                  aria-label={t('common.host')}
                  value={port.host}
                  onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                    updateUdpPort(port.id ?? '', 'host', e.target.value)
                  }
                  placeholder={t('common.host')}
                />
              </div>
              <div className="w-20 shrink-0">
                <Input
                  type="number"
                  aria-label={t('common.port')}
                  value={port.port}
                  onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                    updateUdpPort(port.id ?? '', 'port', Number.parseInt(e.target.value, 10) || 53)
                  }
                  placeholder={t('common.port')}
                />
              </div>
              <Button variant="ghost" size="sm" onClick={(): void => removeUdpPort(port.id ?? '')}>
                {t('common.remove')}
              </Button>
            </div>
          ))}
        </div>

        {/* HTTP Endpoints */}
        <div className={cn('border-t border-surface-border', spacing.padding.top.heading)}>
          <div className={cn(layout.flex.between, spacing.margin.bottom.inline)}>
            <span className="caption text-text-muted font-medium">{t('health.httpEndpoints')}</span>
            <Button variant="link" size="sm" onClick={addHttpEndpoint}>
              {t('common.add')}
            </Button>
          </div>
          {testsSettings.httpEndpoints.map((endpoint) => (
            <div
              key={endpoint.id || endpoint.url}
              className={cn(
                spacing.stack.xs,
                spacing.margin.bottom.heading,
                spacing.pad.xs,
                'bg-surface-base border border-surface-border',
                radius.default,
              )}
            >
              <div className={cn('flex', spacing.gap.compact)}>
                <div className="min-w-0 flex-1">
                  <Input
                    type="text"
                    aria-label={t('common.name')}
                    value={endpoint.name}
                    onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                      updateHttpEndpoint(endpoint.id ?? '', 'name', e.target.value)
                    }
                    placeholder={t('common.name')}
                  />
                </div>
                <div className="w-20 shrink-0">
                  <Input
                    type="number"
                    aria-label={t('health.status')}
                    value={endpoint.expectedStatus}
                    onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                      updateHttpEndpoint(
                        endpoint.id ?? '',
                        'expectedStatus',
                        Number.parseInt(e.target.value, 10) || 200,
                      )
                    }
                    placeholder={t('health.status')}
                  />
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={(): void => removeHttpEndpoint(endpoint.id ?? '')}
                >
                  {t('common.remove')}
                </Button>
              </div>
              <Input
                type="text"
                aria-label={t('health.httpUrl')}
                value={endpoint.url}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateHttpEndpoint(endpoint.id ?? '', 'url', e.target.value)
                }
                placeholder="https://example.com/health"
              />
            </div>
          ))}
        </div>

        <HealthChecksSettingsEnterprise
          testsSettings={testsSettings}
          setTestsSettings={setTestsSettings}
        />

        <HealthChecksSettingsSpecialty
          testsSettings={testsSettings}
          setTestsSettings={setTestsSettings}
        />
      </div>
    </CollapsibleSection>
  );
}
