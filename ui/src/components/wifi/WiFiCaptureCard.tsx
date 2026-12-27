import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { useSetWifiCapture, useWifiCapture } from '../../hooks/useWifiVisibility';
import type { WiFiCaptureResponse } from '../../types/generated/wifi-capture-response';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';
import { HostStepCommand } from '../ui/HostStepCommand';
import { RequireFeature } from '../ui/RequireFeature';
import { WriteGate } from '../ui/WriteGate';

/**
 * WiFiCaptureCard starts and stops the monitor-mode capture. A capture takes
 * the card off its network, so the dialog names what disconnects, and a card
 * the operator is connected over says why it cannot be used. Absent where Seed
 * cannot capture: another system than Linux, or a host with no Wi-Fi card.
 */
export function WiFiCaptureCard() {
  const { t } = useTranslation('pages');
  const statusLabel = useCardStatusLabel();
  const { data, isError } = useWifiCapture();

  if (isError && !data) {
    return (
      <Card title={t('wifi.capture.title')} status="unknown" statusLabel={statusLabel('unknown')}>
        <p data-testid="wifi-capture-error" className="text-sm text-text-muted">
          {t('wifi.capture.loadFailed')}
        </p>
      </Card>
    );
  }
  if (!data?.supported || (data.cards.length === 0 && data.state === 'off' && !data.problem)) {
    return null;
  }
  const status = data.problem ? 'warning' : data.state === 'on' ? 'success' : 'unknown';
  return (
    <Card
      data-testid="wifi-capture-card"
      title={t('wifi.capture.title')}
      subtitle={t('wifi.capture.subtitle')}
      status={status}
      statusLabel={statusLabel(status)}
    >
      <div className="stack">
        <CaptureState capture={data} />
        <WriteGate
          fallback={<p className="text-sm text-text-muted">{t('wifi.capture.operatorOnly')}</p>}
        >
          <CaptureControls capture={data} />
        </WriteGate>
      </div>
    </Card>
  );
}

function CaptureState({ capture }: { capture: WiFiCaptureResponse }) {
  const { t } = useTranslation('pages');
  const { state, card = '', problem, restoreCommand } = capture;
  if (problem === 'not_given_back') {
    return (
      <HostStepCommand
        step={{ command: restoreCommand, shell: 'posix' }}
        reason={t('wifi.capture.problem.not_given_back', { card })}
        testId="wifi-capture-restore"
      />
    );
  }
  if (problem) {
    return (
      <Alert tone="warning" data-testid="wifi-capture-problem">
        {t(`wifi.capture.problem.${problem}`, { card })}
      </Alert>
    );
  }
  return (
    <p data-testid="wifi-capture-state" className="text-sm text-text-secondary">
      {t(`wifi.capture.${state}`, { card })}
    </p>
  );
}

function CaptureControls({ capture }: { capture: WiFiCaptureResponse }) {
  const { t } = useTranslation(['pages', 'common']);
  const [picked, setPicked] = useState<string | null>(null);
  const [asking, setAsking] = useState(false);
  const { mutateAsync, isPending } = useSetWifiCapture();

  const card =
    capture.cards.find((c) => c.name === picked) ??
    capture.cards.find((c) => !c.refusal) ??
    capture.cards[0];
  if (asking && card?.refusal) {
    setAsking(false); // or the question would open by itself once the card is free
  }
  // Not the state: a slow Stop answers after the capture is already shown off.
  const { error, run } = useApiActionError([card?.name]);

  const set = async (target: string | null): Promise<void> => {
    await run(() => mutateAsync(target));
    setAsking(false);
  };

  const stuck = capture.problem === 'not_given_back';
  if (capture.state !== 'off' || stuck) {
    return (
      <div className="stack">
        <Button
          variant="secondary"
          loading={isPending}
          onClick={(): void => void set(null)}
          data-testid="wifi-capture-stop"
        >
          {t(stuck ? 'wifi.capture.putBack' : 'wifi.capture.stop')}
        </Button>
        <ApiActionError error={error} data-testid="wifi-capture-action-error" />
      </div>
    );
  }
  if (!card) {
    return null;
  }
  return (
    <RequireFeature
      feature="wifi_analysis"
      fallback={<p className="text-sm text-text-muted">{t('wifi.tierHint')}</p>}
    >
      <div className="stack">
        <Select
          aria-label={t('wifi.capture.card')}
          value={card.name}
          onValueChange={setPicked}
          options={capture.cards.map((c) => ({
            value: c.name,
            label: c.network ? `${c.name} (${c.network})` : c.name,
          }))}
          data-testid="wifi-capture-select"
        />
        {card.refusal ? (
          <p data-testid="wifi-capture-refusal" className="text-sm text-text-secondary">
            {t(`wifi.capture.refusal.${card.refusal}`, { card: card.name })}
          </p>
        ) : null}
        <Button
          disabled={Boolean(card.refusal)}
          onClick={(): void => setAsking(true)}
          data-testid="wifi-capture-start"
        >
          {t('wifi.capture.start')}
        </Button>
        <ApiActionError error={error} data-testid="wifi-capture-action-error" />
      </div>
      <ConfirmDialog
        open={asking}
        title={t(card.network ? 'wifi.capture.confirmTitle' : 'wifi.capture.confirmPlain', {
          card: card.name,
        })}
        message={
          <>
            <p data-testid="wifi-capture-consequence">
              {card.network
                ? t('wifi.capture.confirmNetwork', { card: card.name, network: card.network })
                : t('wifi.capture.confirmNoNetwork', { card: card.name })}
            </p>
            <p className="mt-2">{t('wifi.capture.confirmRestart')}</p>
            {card.network ? <p className="mt-2">{t('wifi.capture.confirmReconnect')}</p> : null}
          </>
        }
        confirmLabel={t('wifi.capture.start')}
        cancelLabel={t('common:buttons.cancel')}
        closeLabel={t('common:buttons.close')}
        confirming={isPending}
        onConfirm={(): void => void set(card.name)}
        onCancel={(): void => setAsking(false)}
      />
    </RequireFeature>
  );
}
