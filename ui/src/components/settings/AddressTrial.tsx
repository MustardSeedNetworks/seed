/**
 * What Seed itself has set on a Linux interface: a change on trial, with the time
 * left and the ways out of it, one that is kept, or one that the system's own
 * settings ended.
 */

import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import type { JSX } from 'react';
import { useEffect, useState } from 'react';
import { Trans, useTranslation } from 'react-i18next';
import { api } from '../../api/client';
import { cn, spacing } from '../../styles/theme';
import type { IPSettingsSeeds } from '../../types/generated/ip-settings-response';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';

const RELOAD_MS = 5_000;

interface AddressTrialProps {
  interfaceName: string;
  seeds: IPSettingsSeeds;
  onReload: () => void;
}

export function AddressTrial({ interfaceName, seeds, onReload }: AddressTrialProps): JSX.Element {
  const { t } = useTranslation('settings');
  const action = useApiActionError([seeds]);
  const [busy, setBusy] = useState(false);
  const left = useSecondsLeft(seeds);
  // "Go back now" stays usable then: Seed tries again by itself every ten
  // seconds, and the button says why it does not work.
  const overdue = seeds.onTrial && left === 0;

  useEffect(() => {
    if (!overdue) {
      return;
    }
    // Only the server knows whether the time is up.
    if (seeds.secondsLeft > 0) {
      onReload();
    }
    const timer = setInterval(onReload, RELOAD_MS);
    return (): void => clearInterval(timer);
  }, [overdue, onReload, seeds.secondsLeft]);

  const run = async (verb: 'keep' | 'end-trial' | 'reset'): Promise<void> => {
    setBusy(true);
    const address = seeds.address ?? '';
    const result = await action.run(() =>
      api.post(
        `/api/v1/telemetry/ipconfig/settings/${verb}`,
        verb === 'keep' ? { interface: interfaceName, address } : { interface: interfaceName },
      ),
    );
    if (result.ok) {
      onReload();
    }
    setBusy(false);
  };

  const values = { interface: interfaceName, address: seeds.address ?? t('network.dhcp') };
  let text = t('network.trial.removed', values);
  if (seeds.onTrial) {
    text = t('network.trial.running', values);
  } else if (seeds.kept) {
    text = t('network.trial.kept', values);
  }
  const time = `${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}`;

  let remaining = t('network.trial.goingBack');
  if (seeds.secondsLeft > 0) {
    remaining = t(seeds.canKeep ? 'network.trial.left' : 'network.trial.leftCannotKeep', { time });
  }

  return (
    <Alert tone={seeds.kept && !seeds.onTrial ? 'info' : 'warning'} data-testid="address-trial">
      <div className="stack-sm">
        <p>{text}</p>
        {seeds.onTrial ? <p data-testid="address-trial-time">{remaining}</p> : null}
        {seeds.onTrial && !seeds.canKeep ? <p>{t('network.trial.cannotKeep')}</p> : null}
        {seeds.onTrial || seeds.kept ? (
          <>
            <p>
              <Trans
                i18nKey="network.trial.afterwards"
                ns="settings"
                values={values}
                components={{ command: <code className="code break-words" /> }}
              />
            </p>
            <div className={cn('flex flex-wrap', spacing.gap.compact)}>
              {seeds.onTrial && seeds.canKeep ? (
                <Button
                  variant="primary"
                  size="sm"
                  disabled={busy || overdue}
                  onClick={(): Promise<void> => run('keep')}
                >
                  {t('network.trial.keep')}
                </Button>
              ) : null}
              <Button
                variant="secondary"
                size="sm"
                disabled={busy}
                onClick={(): Promise<void> => run(seeds.onTrial ? 'end-trial' : 'reset')}
              >
                {t(seeds.onTrial ? 'network.trial.goBack' : 'network.trial.reset')}
              </Button>
            </div>
          </>
        ) : null}
        <ApiActionError error={action.error} data-testid="address-trial-error" />
      </div>
    </Alert>
  );
}

/**
 * Counts down from what the server said. A page's own clock can stand still while
 * its computer sleeps, and the time of day can be set, so the later of the two counts:
 * at zero the server is asked anyway.
 */
function useSecondsLeft(seeds: IPSettingsSeeds): number {
  const [passed, setPassed] = useState(0);
  useEffect(() => {
    const start = performance.now();
    const date = Date.now();
    setPassed(0);
    if (!seeds.onTrial) {
      return;
    }
    const timer = setInterval(() => {
      const ms = Math.max(performance.now() - start, Date.now() - date);
      setPassed(Math.floor(ms / 1000));
    }, 1000);
    return (): void => clearInterval(timer);
  }, [seeds]);
  return Math.max(0, seeds.secondsLeft - passed);
}
