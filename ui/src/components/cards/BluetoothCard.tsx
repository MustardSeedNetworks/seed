/**
 * BluetoothCard — discover and surface nearby Bluetooth devices.
 *
 * Runs a scan through the unified jobs spine (useBluetoothScan → bluetooth-scan
 * job) and shows what it found on the card itself: how many devices, how many
 * are connected, the strongest few, and a labelled button to the full-screen
 * device table (decoded vendor / GATT service / appearance per device, BT.1).
 * The table used to sit behind an icon-only header button that the operator
 * never found, so a scan read as "18 found" with nothing shown (D-SEED-142).
 * Self-contained — it owns its own scan state, like the other security cards.
 *
 * Bluetooth / BLE / RSSI are protocol nouns (Do-Not-Translate).
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card, type CardStatus } from '@mustardseednetworks/ui-shared/Card';
import { Spinner } from '@mustardseednetworks/ui-shared/Spinner';
import type React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useBluetoothScan } from '../../hooks/useBluetoothScan';
import { useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { LogComponents, logger } from '../../lib/logger';
import { icon as iconTokens } from '../../styles/theme';
import { ApiActionError } from '../ui/ApiActionError';
import { Bluetooth, X } from '../ui/Icons';
import { BluetoothDeviceModal } from './BluetoothDeviceModal';
import { deviceKey, displayName, rssiLabel, strongest } from './bluetoothDevice';

/** How many devices the card lists before the full table. */
const CARD_DEVICES = 5;

export function BluetoothCard(): React.ReactElement {
  const { t } = useTranslation('cards');
  const labelFor = useCardStatusLabel();
  const { running, status: scanStatus, devices, stats, startScan, cancelScan } = useBluetoothScan();
  const [isModalOpen, setIsModalOpen] = useState(false);
  // A failed start or stop is already in scanStatus.error, shown inline.
  const startInBackground = (): void => {
    startScan().catch((err: unknown) => {
      logger.error(LogComponents.DISCOVERY, 'Bluetooth scan did not start', err);
    });
  };
  const cancelInBackground = (): void => {
    cancelScan().catch((err: unknown) => {
      logger.error(LogComponents.DISCOVERY, 'Bluetooth scan did not stop', err);
    });
  };

  const hasResult = scanStatus.state === 'complete' || devices.length > 0;
  const cardStatus: CardStatus = (() => {
    if (running) {
      return 'loading';
    }
    if (scanStatus.error) {
      return 'error';
    }
    return hasResult ? 'success' : 'unknown';
  })();

  return (
    <Card
      title={t('bluetooth.title')}
      icon={<Bluetooth className={iconTokens.size.md} />}
      status={cardStatus}
      statusLabel={labelFor(cardStatus)}
      data-testid="card"
    >
      <div className="stack-sm">
        <p className="body-small text-text-muted">{t('bluetooth.description')}</p>

        {hasResult ? (
          <div className="flex items-baseline gap-tight" data-testid="bluetooth-device-count">
            <span className="heading-2 text-text-primary">{devices.length}</span>
            <span className="body-small text-text-muted">
              {t('bluetooth.devicesFound', { count: devices.length })}
              {stats && stats.connectedDevices > 0
                ? ` · ${t('bluetooth.connectedCount', {
                    count: stats.connectedDevices,
                    defaultValue: `${stats.connectedDevices} connected`,
                  })}`
                : ''}
            </span>
          </div>
        ) : null}

        {devices.length > 0 ? (
          <>
            <ul className="stack-xs" data-testid="bluetooth-top-devices">
              {strongest(devices, CARD_DEVICES).map((d) => (
                <li key={deviceKey(d)} className="flex-between body-small gap-compact">
                  <span className="text-text-primary truncate">{displayName(d)}</span>
                  <span className="text-text-muted shrink-0">{rssiLabel(d.rssi)}</span>
                </li>
              ))}
            </ul>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => setIsModalOpen(true)}
              data-testid="bluetooth-view-all"
            >
              {t('bluetooth.viewAll', { count: devices.length })}
            </Button>
          </>
        ) : null}

        {running ? (
          <div className="flex items-center gap-compact" data-testid="bluetooth-scanning">
            <Spinner className="text-brand-primary" />
            <span className="body-small text-text-secondary">{t('bluetooth.scanning')}</span>
            <Button
              variant="secondary"
              size="xs"
              icon={<X className={iconTokens.size.xs} />}
              disabled={scanStatus.jobId === ''}
              onClick={() => cancelInBackground()}
              data-testid="bluetooth-cancel-button"
              aria-label={t('bluetooth.cancel')}
              className="ml-auto"
            >
              <span className="hidden sm:inline">{t('bluetooth.cancel')}</span>
            </Button>
          </div>
        ) : (
          <Button
            variant="primary"
            onClick={() => startInBackground()}
            data-testid="bluetooth-scan-button"
          >
            {t('bluetooth.scanButton')}
          </Button>
        )}

        <ApiActionError
          error={scanStatus.error}
          onRetry={running ? undefined : startInBackground}
          data-testid="bluetooth-action-error"
        />
      </div>

      <BluetoothDeviceModal
        isOpen={isModalOpen}
        onClose={() => setIsModalOpen(false)}
        devices={devices}
        stats={stats}
      />
    </Card>
  );
}
