import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';

/** Wireless interface selection, scanning and saved network configuration. */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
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
import type { ConnectionResult } from '../../../types/generated/wifi-connection-result';
import type {
  SavedNetwork,
  WiFiSavedNetworksResponse,
} from '../../../types/generated/wifi-saved-networks-response';
import type { ScannedNetwork, WiFiScanResponse } from '../../../types/generated/wifi-scan-response';
import type { SaveStatus, WiFiSettings as WiFiSettingsType } from '../../../types/settings';
import { ApiActionError, useApiActionError } from '../../ui/ApiActionError';
import { Wifi } from '../../ui/Icons';
import { AutoSaveIndicator } from './AutoSaveIndicator';

const logUnexpected = (err: unknown): void => {
  logger.error(LogComponents.WIFI, 'Unexpected Wi-Fi settings failure', err);
};

interface WiFiSettingsProps {
  wifiSettings: WiFiSettingsType;
  setWifiSettings: React.Dispatch<React.SetStateAction<WiFiSettingsType>>;
  wifiStatus: SaveStatus;
}

/**
 * Settings section for WiFi scanning configuration, adapter selection, and connection management.
 */
/**
 * SavedNetworks — the remembered-network list and its Forget controls.
 *
 * Split out of WiFiSettings because that component sits at the cognitive
 * complexity ceiling: adding the role check to the three action controls
 * pushed it from 40 to 41. The list is self-contained, so extracting it is
 * the fix rather than raising the ceiling.
 */
function SavedNetworks({
  networks,
  canWrite,
  readOnlyReason,
  onForget,
}: {
  networks: SavedNetwork[];
  canWrite: boolean;
  readOnlyReason: string;
  onForget: (ssid: string) => void;
}): React.ReactElement | null {
  const { t } = useTranslation(['settings', 'errors']);

  if (networks.length === 0) {
    return null;
  }

  return (
    <div className="border-t border-surface-border pt-heading">
      <span className="body-small font-medium text-text-primary block mb-2">
        {t('wifi.savedNetworks')}
      </span>
      <div
        className={cn(
          'max-h-32 overflow-y-auto',
          'border border-surface-border',
          radius.default,
          'bg-surface-base',
        )}
      >
        {networks.map((network) => (
          <div
            key={network.uuid || network.ssid}
            className={cn(
              'flex-between px-3 py-row',
              'border-b border-surface-border last:border-b-0',
            )}
          >
            <span className="body-small text-text-primary">{network.ssid}</span>
            <Tooltip text={canWrite ? undefined : readOnlyReason}>
              <button
                type="button"
                onClick={(): void => onForget(network.ssid)}
                disabled={!canWrite}
                className="caption text-status-error hover:underline disabled:text-text-disabled disabled:no-underline"
              >
                {t('wifi.forget')}
              </button>
            </Tooltip>
          </div>
        ))}
      </div>
    </div>
  );
}

export function WiFiSettings({ wifiSettings, setWifiSettings, wifiStatus }: WiFiSettingsProps) {
  const { t } = useTranslation(['settings', 'errors']);
  const { t: tCommon } = useTranslation('common');

  // State for network scanning and connection
  const [networks, setNetworks] = useState<ScannedNetwork[]>([]);
  const [scanning, setScanning] = useState(false);
  const [scanError, setScanError] = useState<ActionErrorValue | null>(null);
  // connect / disconnect / forget all POST or DELETE against routes the
  // backend registers with minRole: op, so a viewer's click can only 403
  // (#1254). Disabled with a reason rather than hidden, matching the
  // API-tokens section beside it.
  const { canWrite } = useRole();
  const [connecting, setConnecting] = useState(false);
  const [connectionMessage, setConnectionMessage] = useState<string | null>(null);
  /** Shown on every Wi-Fi action a viewer cannot perform (#1254). */
  const readOnlyReason = t('wifi.readOnlyReason');
  const [selectedNetwork, setSelectedNetwork] = useState<ScannedNetwork | null>(null);
  const [password, setPassword] = useState('');
  const [savedNetworks, setSavedNetworks] = useState<SavedNetwork[]>([]);
  const [showPassword, setShowPassword] = useState(false);
  const connectionAction = useApiActionError([selectedNetwork, password, savedNetworks]);

  // Scan for available networks
  const scanNetworks = async () => {
    setScanning(true);
    setScanError(null);
    await api
      .get<WiFiScanResponse>(`/api/v1/wifi/wifi/scan?interface=${wifiSettings.interface}`)
      .then((response) => {
        if (response?.networks) {
          // Filter out hidden networks (empty SSID) and sort by signal strength
          const visibleNetworks = response.networks
            .filter((n) => n.ssid && n.ssid.trim() !== '')
            .sort((a, b) => b.signal - a.signal);
          setNetworks(visibleNetworks);
        }
        if (response?.error) {
          setScanError({
            message: response.error,
            ...(response.remediation ? { hint: response.remediation } : {}),
          });
        }
      })
      .catch((err: unknown) => {
        setScanError(toApiError(err));
      });
    setScanning(false);
  };

  // Load saved networks
  const loadSavedNetworks = async () => {
    await api
      .get<WiFiSavedNetworksResponse>('/api/v1/wifi/wifi/saved')
      .then((response) => {
        if (response?.networks) {
          setSavedNetworks(response.networks);
        }
      })
      .catch((err: unknown) => {
        logger.error(LogComponents.WIFI, 'Failed to load saved Wi-Fi networks', err);
      });
  };

  // Connect to a network
  const connectToNetwork = async () => {
    if (!selectedNetwork) {
      return;
    }

    setConnecting(true);
    setConnectionMessage(null);
    const { ssid } = selectedNetwork;
    const result = await connectionAction.run(() =>
      api.post<ConnectionResult>('/api/v1/wifi/wifi/connect', { ssid, password }),
    );
    if (result.ok && !result.value?.success) {
      connectionAction.setError({
        message: result.value?.message || t('errors:network.connectionFailed'),
      });
    } else if (result.ok) {
      setConnectionMessage(t('wifi.connectedTo', { ssid }));
      setSelectedNetwork(null);
      setPassword('');
      await loadSavedNetworks();
    }
    setConnecting(false);
  };

  // Disconnect from current network
  const disconnectNetwork = async () => {
    setConnecting(true);
    setConnectionMessage(null);
    const result = await connectionAction.run(() =>
      api.post<ConnectionResult>('/api/v1/wifi/wifi/disconnect', {}),
    );
    if (result.ok && !result.value?.success) {
      connectionAction.setError({
        message: result.value?.message || t('errors:wifi.disconnectFailed'),
      });
    } else if (result.ok) {
      setConnectionMessage(t('wifi.disconnected'));
    }
    setConnecting(false);
  };

  // Forget a saved network
  const forgetNetwork = async (ssid: string) => {
    const result = await connectionAction.run(() =>
      api.delete(`/api/v1/wifi/wifi/forget?ssid=${encodeURIComponent(ssid)}`),
    );
    if (result.ok) {
      await loadSavedNetworks();
    }
  };

  // Auto-scan networks and load saved networks on mount, refresh every 30s
  useEffect(() => {
    if (wifiSettings.isWireless) {
      // Initial load
      loadSavedNetworks().catch(logUnexpected);
      scanNetworks().catch(logUnexpected);

      // Auto-refresh scan every 30 seconds
      const interval = setInterval(() => {
        scanNetworks().catch(logUnexpected);
      }, 30000);

      return (): void => clearInterval(interval);
    }
  }, [wifiSettings.isWireless, loadSavedNetworks, scanNetworks]);

  // Get signal strength indicator
  const getSignalBars = (signal: number): string => {
    if (signal >= -50) {
      return '████';
    }
    if (signal >= -60) {
      return '███░';
    }
    if (signal >= -70) {
      return '██░░';
    }
    if (signal >= -80) {
      return '█░░░';
    }
    return '░░░░';
  };

  const getSignalColor = (signal: number): string => {
    if (signal >= -50) {
      return statusColor.text.success;
    }
    if (signal >= -60) {
      return statusColor.text.success;
    }
    if (signal >= -70) {
      return statusColor.text.warning;
    }
    return statusColor.text.error;
  };

  return (
    <CollapsibleSection
      title={
        <div className={layout.inline.default}>
          <Wifi className={iconTokens.size.sm} />
          <span>{t('sections.wifi')}</span>
          <AutoSaveIndicator status={wifiStatus} />
        </div>
      }
    >
      <div className="stack-md">
        {/* Interface Selection */}
        <div>
          <FormField id="wifi-interface" label={t('wifi.title')}>
            {(control) =>
              wifiSettings.availableWifi.length > 0 ? (
                <Select
                  {...control}
                  value={wifiSettings.interface}
                  onValueChange={(value): void =>
                    setWifiSettings((prev) => ({
                      ...prev,
                      interface: value,
                    }))
                  }
                  options={wifiSettings.availableWifi.map((iface) => ({
                    value: iface,
                    label: iface,
                  }))}
                />
              ) : (
                <Input
                  {...control}
                  value={wifiSettings.interface}
                  onChange={(e): void =>
                    setWifiSettings((prev) => ({
                      ...prev,
                      interface: e.target.value,
                    }))
                  }
                  placeholder="wlan0 or en0"
                />
              )
            }
          </FormField>
          <p className={cn('caption text-text-muted', spacing.margin.top.tight)}>
            {wifiSettings.isWireless ? t('wifi.wirelessMonitoring') : t('wifi.noWireless')}
          </p>
        </div>

        {/* WiFi Network Connection - only show if wireless adapter available */}
        {wifiSettings.isWireless ? (
          <>
            {/* Available Networks */}
            <div className="border-t border-surface-border pt-heading">
              <div className="flex-between">
                <span className="body-small font-medium text-text-primary">
                  {t('wifi.availableNetworks')}{' '}
                  {scanning ? (
                    <span className="text-text-muted">{t('wifi.scanningInline')}</span>
                  ) : null}
                </span>
                <button
                  type="button"
                  onClick={scanNetworks}
                  disabled={scanning}
                  className={cn(
                    'caption font-medium',
                    spacing.chip.md,
                    radius.default,
                    'bg-surface-hover text-text-primary border border-surface-border',
                    'hover:bg-surface-border disabled:control-disabled',
                  )}
                >
                  ↻ {t('wifi.refresh')}
                </button>
              </div>

              <ApiActionError
                error={scanError}
                onRetry={scanNetworks}
                data-testid="wifi-scan-action-error"
              />

              {/* Loading state when no networks yet */}
              {networks.length === 0 && scanning && (
                <p className="caption text-text-muted mt-inline">{t('wifi.scanning')}</p>
              )}

              {/* No networks found */}
              {networks.length === 0 && !scanning && !scanError && (
                <p className="caption text-text-muted mt-inline">{t('wifi.noNetworks')}</p>
              )}

              {/* Network List */}
              {networks.length > 0 && (
                <div
                  className={cn(
                    'mt-inline max-h-48 overflow-y-auto',
                    'border border-surface-border',
                    radius.default,
                    'bg-surface-base',
                  )}
                >
                  {networks.map((network) => (
                    <button
                      type="button"
                      key={network.bssid}
                      onClick={(): void => {
                        setSelectedNetwork(network);
                        setPassword('');
                        setConnectionMessage(null);
                      }}
                      className={cn(
                        'w-full text-left px-3 py-row',
                        'border-b border-surface-border last:border-b-0',
                        'hover:bg-surface-hover',
                        selectedNetwork?.bssid === network.bssid && 'bg-brand-primary/10',
                      )}
                    >
                      <div className="flex-between">
                        <div>
                          <span className="body-small text-text-primary">{network.ssid}</span>
                          <span className="caption text-text-muted ml-inline">
                            {network.security}
                          </span>
                        </div>
                        <div className="flex items-center gap-compact">
                          <span className="caption text-text-muted">
                            {t('wifi.channelShort', { channel: network.channel })}
                          </span>
                          <span className={cn('font-mono caption', getSignalColor(network.signal))}>
                            {getSignalBars(network.signal)}
                          </span>
                        </div>
                      </div>
                    </button>
                  ))}
                </div>
              )}

              {/* Connection Dialog */}
              {selectedNetwork ? (
                <div
                  className={cn(
                    'mt-heading pad-sm',
                    'border border-surface-border',
                    radius.default,
                    'bg-surface-sunken',
                  )}
                >
                  <div className="flex-between mb-2">
                    <span className="body-small font-medium text-text-primary">
                      {t('wifi.connectTo', { ssid: selectedNetwork.ssid })}
                    </span>
                    <button
                      type="button"
                      onClick={(): void => {
                        setSelectedNetwork(null);
                        setPassword('');
                      }}
                      className="caption text-text-muted hover:text-text-primary"
                    >
                      {tCommon('buttons.cancel')}
                    </button>
                  </div>

                  {selectedNetwork.security !== 'Open' ? (
                    <div className="relative mb-2">
                      <Input
                        type={showPassword ? 'text' : 'password'}
                        value={password}
                        onChange={(e): void => setPassword(e.target.value)}
                        placeholder={t('wifi.password')}
                        aria-label={t('wifi.password')}
                        className="pr-16"
                        onKeyDown={(e: React.KeyboardEvent): void => {
                          if (e.key === 'Enter' && password) {
                            connectToNetwork().catch(logUnexpected);
                          }
                        }}
                      />
                      <button
                        type="button"
                        onClick={(): void => setShowPassword(!showPassword)}
                        className="absolute right-2 top-1/2 -translate-y-1/2 caption text-text-muted hover:text-text-primary"
                      >
                        {showPassword ? t('wifi.hide') : t('wifi.show')}
                      </button>
                    </div>
                  ) : null}

                  <Tooltip text={canWrite ? undefined : readOnlyReason}>
                    <button
                      type="button"
                      onClick={connectToNetwork}
                      disabled={
                        !canWrite ||
                        connecting ||
                        (selectedNetwork.security !== 'Open' && !password)
                      }
                      className={cn(
                        'w-full',
                        'body-small font-medium',
                        spacing.chip.lg,
                        radius.default,
                        'bg-brand-primary text-on-brand',
                        'hover:bg-brand-accent disabled:control-disabled',
                      )}
                    >
                      {connecting ? t('wifi.connecting') : t('wifi.connect')}
                    </button>
                  </Tooltip>
                </div>
              ) : null}

              {/* Connection Status */}
              {connectionMessage ? (
                <p className={cn('caption mt-inline', statusColor.text.success)}>
                  {connectionMessage}
                </p>
              ) : null}
              <ApiActionError
                error={connectionAction.error}
                data-testid="wifi-connection-action-error"
              />
            </div>

            {/* Current Connection / Disconnect */}
            <div className="border-t border-surface-border pt-heading">
              <div className="flex-between">
                <span className="body-small font-medium text-text-primary">
                  {t('wifi.connection')}
                </span>
                <Tooltip text={canWrite ? undefined : readOnlyReason}>
                  <button
                    type="button"
                    onClick={disconnectNetwork}
                    disabled={!canWrite || connecting}
                    className={cn(
                      'caption font-medium',
                      spacing.chip.md,
                      radius.default,
                      'bg-status-error/10 text-status-error-strong border border-status-error/20',
                      'hover:bg-status-error/20 disabled:control-disabled',
                    )}
                  >
                    {t('wifi.disconnect')}
                  </button>
                </Tooltip>
              </div>
            </div>

            <SavedNetworks
              networks={savedNetworks}
              canWrite={canWrite}
              readOnlyReason={readOnlyReason}
              onForget={(ssid): void => {
                forgetNetwork(ssid).catch(logUnexpected);
              }}
            />
          </>
        ) : null}
      </div>
    </CollapsibleSection>
  );
}
