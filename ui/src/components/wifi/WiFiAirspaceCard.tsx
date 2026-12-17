import { Card } from '@mustardseednetworks/ui-shared/Card';
import { useTranslation } from 'react-i18next';
import { useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { useWifiAirspace } from '../../hooks/useWifiVisibility';
import { WiFiAirspaceTree } from './WiFiAirspaceTree';
import { WiFiCaptureStatus } from './WiFiCaptureStatus';
import { WiFiNeedsCapture } from './WiFiNeedsCapture';

/**
 * WiFiAirspaceCard is the container for the live airspace tree: it polls the
 * Starter-gated /wifi/airspace endpoint and renders the capture status plus the
 * SSID -> AP -> BSSID -> client hierarchy. Below Pro the clients are withheld,
 * which the status and tree state rather than showing as zero.
 */
export function WiFiAirspaceCard() {
  const { t } = useTranslation('pages');
  const statusLabel = useCardStatusLabel();
  const { data, isLoading, isError } = useWifiAirspace();

  const status = data?.status.captureActive ? 'success' : 'unknown';

  return (
    <Card
      data-testid="card"
      title={t('wifi.airspaceTitle')}
      subtitle={t('wifi.airspaceSubtitle')}
      status={status}
      statusLabel={statusLabel(status)}
    >
      {isLoading ? (
        <p data-testid="wifi-airspace-loading" className="text-sm text-text-muted">
          {t('wifi.airspaceLoading')}
        </p>
      ) : isError || !data ? (
        <p data-testid="wifi-airspace-error" className="text-sm text-text-muted">
          {t('wifi.airspaceUnavailable')}
        </p>
      ) : (
        <div className="stack-md">
          <WiFiCaptureStatus status={data.status} clientsWithheld={data.clientsWithheld} />
          <WiFiNeedsCapture rules={data.status.needsCapture} />
          <WiFiAirspaceTree ssids={data.ssids} clientsWithheld={data.clientsWithheld} />
        </div>
      )}
    </Card>
  );
}
